package httpclient

import (
	"encoding/json"
	"math"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestRawJSONRequestLimit preserves exact replay bytes at the configured
// boundary and rejects a larger raw document before copying or dispatching it.
func TestRawJSONRequestLimit(t *testing.T) {
	var calls atomic.Int32
	executor := requestExecutor(t, func(writer http.ResponseWriter, request *http.Request) {
		calls.Add(1)
		writeResponse(t, writer, http.StatusOK)
	})
	executor.config.MaxRequestBytes = int64(len(`{"x":1}`))
	operation := Request{Method: http.MethodPost, Path: "/private/sandbox/exchange/orders/simulate", Signed: true}

	atLimit := json.RawMessage(`{"x":1}`)
	operation.Body = atLimit
	if _, err := Do[json.RawMessage](t.Context(), executor, operation); err != nil {
		t.Fatalf("raw JSON at exact limit failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("raw JSON at exact limit made %d calls, want one", calls.Load())
	}

	tooLarge := json.RawMessage(`{"x":10}`)
	operation.Body = tooLarge
	_, err := Do[json.RawMessage](t.Context(), executor, operation)
	if err == nil || !strings.Contains(err.Error(), "size limit") || calls.Load() != 1 {
		t.Fatalf("oversized raw JSON = %v, network calls = %d", err, calls.Load())
	}
}

// TestTypedJSONRequestLimit checks the actual encoded boundary, including
// HTML and Unicode escaping, without letting an oversized body reach HTTP.
func TestTypedJSONRequestLimit(t *testing.T) {
	var calls atomic.Int32
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeResponse(t, writer, http.StatusOK)
	})
	body := map[string]any{"note": "<&\u2028"}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	operation := Request{
		Method: http.MethodPost, Path: "/private/sandbox/exchange/orders/simulate", Signed: true, Body: body,
	}
	executor.config.MaxRequestBytes = int64(len(encoded))
	if _, err := Do[json.RawMessage](t.Context(), executor, operation); err != nil {
		t.Fatalf("typed JSON at exact encoded limit failed: %v", err)
	}
	executor.config.MaxRequestBytes--
	_, err = Do[json.RawMessage](t.Context(), executor, operation)
	if err == nil || !strings.Contains(err.Error(), "size limit") || calls.Load() != 1 {
		t.Fatalf("oversized typed JSON = %v, network calls = %d", err, calls.Load())
	}

	// Escaping expands this small resident string beyond a short configured
	// limit. The preflight rejects it before json.Marshal builds the expansion.
	executor.config.MaxRequestBytes = 1024
	operation.Body = map[string]any{"note": strings.Repeat("<", 1024)}
	_, err = Do[json.RawMessage](t.Context(), executor, operation)
	if err == nil || !strings.Contains(err.Error(), "size limit") || calls.Load() != 1 {
		t.Fatalf("escape-heavy JSON = %v, network calls = %d", err, calls.Load())
	}
}

// TestJSONPreflightRejectsPrimitiveCollectionsBeforeEncoding checks that a
// small configured byte limit stops broad scalar arrays and maps before the
// standard encoder visits or sorts their contents.
func TestJSONPreflightRejectsPrimitiveCollectionsBeforeEncoding(t *testing.T) {
	const maxBytes int64 = 1024
	const itemCount = 10_000

	numericKeys := make(map[int]int, itemCount)
	for index := range itemCount {
		numericKeys[index] = index
	}

	tests := []struct {
		name  string
		value any
	}{
		{name: "booleans", value: make([]bool, itemCount)},
		{name: "integers", value: make([]int, itemCount)},
		{name: "floats", value: make([]float64, itemCount)},
		{name: "numeric map keys", value: numericKeys},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			guard := jsonInputGuard{maxBytes: maxBytes}
			err := guard.visit(reflect.ValueOf(test.value), 0)
			if err == nil || !strings.Contains(err.Error(), "size limit") || guard.nodes != 1 {
				t.Fatalf("preflight = %v, visited nodes = %d; want early size rejection", err, guard.nodes)
			}

			if _, err := MarshalJSONWithLimit(test.value, maxBytes); err == nil ||
				!strings.Contains(err.Error(), "size limit") {
				t.Fatalf("oversized primitive collection = %v, want size limit", err)
			}
		})
	}
}

// TestJSONPreflightPreservesExactScalarBoundary keeps mixed primitive values
// and numeric map keys valid at their actual JSON length, then rejects one
// byte less without changing the caller's body.
func TestJSONPreflightPreservesExactScalarBoundary(t *testing.T) {
	value := map[int]any{
		-7: []any{true, false, nil, 42, 1.25, ""},
		15: []byte{0, 1, 2},
	}
	expected, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := MarshalJSONWithLimit(value, int64(len(expected)))
	if err != nil || string(actual) != string(expected) {
		t.Fatalf("at exact limit: JSON = %q, error = %v, want %q", actual, err, expected)
	}
	if _, err := MarshalJSONWithLimit(value, int64(len(expected)-1)); err == nil ||
		!strings.Contains(err.Error(), "size limit") {
		t.Fatalf("one byte below exact limit = %v, want size limit", err)
	}
}

// TestJSONPreflightPreservesNumberBoundary accounts for json.Number's raw
// numeric spelling, including its empty-value fallback to zero.
func TestJSONPreflightPreservesNumberBoundary(t *testing.T) {
	for _, number := range []json.Number{"", "12345678901234567890", "-1.25e+30"} {
		body := map[string]any{"number": number}
		expected, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		actual, err := MarshalJSONWithLimit(body, int64(len(expected)))
		if err != nil || string(actual) != string(expected) {
			t.Fatalf("number %q at exact limit: JSON = %q, error = %v, want %q", number, actual, err, expected)
		}
		if _, err := MarshalJSONWithLimit(body, int64(len(expected)-1)); err == nil ||
			!strings.Contains(err.Error(), "size limit") {
			t.Fatalf("number %q one byte below exact limit = %v, want size limit", number, err)
		}
	}
}

// TestJSONPreflightMeasuresFloatSpellings compares preflight widths with the
// standard encoder around exponent cutoffs and at the exact request limit.
func TestJSONPreflightMeasuresFloatSpellings(t *testing.T) {
	type namedFloat32 float32
	type namedFloat64 float64

	tests := []struct {
		name  string
		value any
	}{
		{name: "float64 zero", value: float64(0)},
		{name: "float64 negative zero", value: math.Copysign(0, -1)},
		{name: "float64 below lower cutoff", value: math.Nextafter(1e-6, 0)},
		{name: "float64 at lower cutoff", value: float64(1e-6)},
		{name: "float64 below upper cutoff", value: math.Nextafter(1e21, 0)},
		{name: "float64 at upper cutoff", value: float64(1e21)},
		{name: "float64 max", value: math.MaxFloat64},
		{name: "float64 minimum positive", value: math.SmallestNonzeroFloat64},
		{name: "named float64", value: namedFloat64(-1.2345678901234567e-9)},
		{name: "float32 negative zero", value: float32(math.Copysign(0, -1))},
		{name: "float32 below lower cutoff", value: math.Nextafter32(1e-6, 0)},
		{name: "float32 at lower cutoff", value: float32(1e-6)},
		{name: "float32 below upper cutoff", value: math.Nextafter32(1e21, 0)},
		{name: "float32 at upper cutoff", value: float32(1e21)},
		{name: "float32 max", value: float32(math.MaxFloat32)},
		{name: "named float32", value: namedFloat32(-1.234567e-9)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := reflect.ValueOf(test.value)
			expectedNumber, err := json.Marshal(test.value)
			if err != nil {
				t.Fatal(err)
			}
			width, err := floatJSONBytes(value.Float(), value.Type().Bits())
			if err != nil || width != int64(len(expectedNumber)) {
				t.Fatalf("preflight width = %d, error = %v, encoded number = %q", width, err, expectedNumber)
			}

			body := map[string]any{"value": test.value}
			expectedBody, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			actual, err := MarshalJSONWithLimit(body, int64(len(expectedBody)))
			if err != nil || string(actual) != string(expectedBody) {
				t.Fatalf("at exact limit: JSON = %q, error = %v, want %q", actual, err, expectedBody)
			}
			if _, err := MarshalJSONWithLimit(body, int64(len(expectedBody)-1)); err == nil ||
				!strings.Contains(err.Error(), "size limit") {
				t.Fatalf("one byte below exact limit = %v, want size limit", err)
			}
		})
	}
}

// TestJSONPreflightRejectsLargeFloatCollectionBeforeEncoding verifies that
// long finite spellings consume the configured budget during traversal, well
// before the encoder could allocate the full array or sort a containing map.
func TestJSONPreflightRejectsLargeFloatCollectionBeforeEncoding(t *testing.T) {
	const maxBytes int64 = 64 << 10
	values := make([]float64, 32_000)
	for index := range values {
		values[index] = math.MaxFloat64
	}
	body := map[string]any{"stress": values}
	guard := jsonInputGuard{maxBytes: maxBytes}
	err := guard.visit(reflect.ValueOf(body), 0)
	if err == nil || !strings.Contains(err.Error(), "size limit") || guard.nodes >= 4_000 {
		t.Fatalf("preflight = %v, visited nodes = %d; want early size rejection", err, guard.nodes)
	}
	if _, err := MarshalJSONWithLimit(body, maxBytes); err == nil ||
		!strings.Contains(err.Error(), "size limit") {
		t.Fatalf("oversized float collection = %v, want size limit", err)
	}
}

// TestJSONPreflightRejectsArbitraryStructCollection ensures a caller-owned
// struct is rejected at its first element, before a large array is encoded.
func TestJSONPreflightRejectsArbitraryStructCollection(t *testing.T) {
	const maxBytes int64 = 64 << 10
	body := map[string]any{"items": make([]struct{}, 32_000)}
	guard := jsonInputGuard{maxBytes: maxBytes}
	err := guard.visit(reflect.ValueOf(body), 0)
	if err == nil || !strings.Contains(err.Error(), "unsupported JSON struct") || guard.nodes != 4 {
		t.Fatalf("preflight = %v, visited nodes = %d; want early unsupported-struct rejection", err, guard.nodes)
	}
	if _, err := MarshalJSONWithLimit(body, maxBytes); err == nil ||
		!strings.Contains(err.Error(), "unsupported JSON struct") {
		t.Fatalf("arbitrary struct collection = %v, want unsupported-struct error", err)
	}
}

// TestJSONPreflightRejectsNonFiniteFloats keeps unsupported JSON numbers out
// of the encoder for both built-in widths and nested dynamic request fields.
func TestJSONPreflightRejectsNonFiniteFloats(t *testing.T) {
	values := []any{math.NaN(), math.Inf(1), math.Inf(-1), float32(math.Inf(1))}
	for _, value := range values {
		if _, err := MarshalJSONWithLimit(map[string]any{"number": value}, 1024); err == nil ||
			!strings.Contains(err.Error(), "could not be encoded as JSON") {
			t.Fatalf("non-finite number %T = %v, want JSON encoding error", value, err)
		}
	}
}

// TestJSONPreflightRejectsUnknownMarshalers ensures a dynamic field cannot
// generate an unbounded result from a tiny input before the SDK's size check.
func TestJSONPreflightRejectsUnknownMarshalers(t *testing.T) {
	var calls atomic.Int32
	input := arbitraryMarshaler{calls: &calls}
	_, err := MarshalJSONWithLimit(map[string]any{"value": input}, DefaultMaxRequestBytes)
	if err == nil || !strings.Contains(err.Error(), "unsupported JSON marshaler") || calls.Load() != 0 {
		t.Fatalf("custom marshaler = %v, invocations = %d", err, calls.Load())
	}
}

// TestJSONPreflightRejectsDiagnosticOnlyInputs prevents the redacted JSON of
// URL, header, and multipart types from becoming an outbound JSON body.
func TestJSONPreflightRejectsDiagnosticOnlyInputs(t *testing.T) {
	for _, testcase := range []struct {
		name  string
		value any
	}{
		{name: "query", value: api.Query{"filter": "synthetic"}},
		{name: "request options", value: api.RequestOptions{IdempotencyKey: "synthetic-key"}},
		{name: "upload", value: api.Upload{Filename: "file.bin", Content: []byte("synthetic")}},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			body, err := MarshalJSONWithLimit(map[string]any{"input": testcase.value}, DefaultMaxRequestBytes)
			if err == nil || !strings.Contains(err.Error(), "unsupported JSON marshaler") || len(body) != 0 {
				t.Fatalf("diagnostic-only input produced JSON body %s, error = %v", body, err)
			}
		})
	}
}

// TestJSONPreflightRejectsDefinedByteMarshalers keeps the byte-slice fast
// path from hiding per-element custom encoders on named uint8 types.
func TestJSONPreflightRejectsDefinedByteMarshalers(t *testing.T) {
	arbitraryByteCalls.Store(0)
	input := []arbitraryByte{1}
	_, err := MarshalJSONWithLimit(input, DefaultMaxRequestBytes)
	if err == nil || !strings.Contains(err.Error(), "unsupported JSON marshaler") || arbitraryByteCalls.Load() != 0 {
		t.Fatalf("defined byte marshaler = %v, invocations = %d", err, arbitraryByteCalls.Load())
	}
}

// TestJSONPreflightAllowsPlainDefinedBytes preserves the standard encoder's
// base64 behavior for named uint8 slices without custom element methods.
func TestJSONPreflightAllowsPlainDefinedBytes(t *testing.T) {
	input := make([]plainByte, maxRequestNodes+1)
	encoded, err := MarshalJSONWithLimit(input, DefaultMaxRequestBytes)
	if err != nil || len(encoded) == 0 || encoded[0] != '"' {
		t.Fatalf("plain named byte slice length = %d, error = %v", len(encoded), err)
	}
}

// TestJSONPreflightRejectsCycles rejects recursive dynamic maps before the
// standard encoder has to discover their cycle after repeated traversal.
func TestJSONPreflightRejectsCycles(t *testing.T) {
	cyclic := make(map[string]any)
	cyclic["again"] = cyclic
	if _, err := MarshalJSONWithLimit(cyclic, DefaultMaxRequestBytes); err == nil ||
		!strings.Contains(err.Error(), "complexity limit") {
		t.Fatalf("cyclic JSON = %v, want bounded traversal error", err)
	}
}

// TestJSONPreflightRejectsReflectedStructs keeps tag and field-promotion rules
// supplied by callers out of the bounded SDK request encoder.
func TestJSONPreflightRejectsReflectedStructs(t *testing.T) {
	valueType := reflect.StructOf([]reflect.StructField{{
		Name: "Value", Type: reflect.TypeFor[string](), Tag: `json:"value,string"`,
	}})
	value := reflect.New(valueType).Elem().Interface()
	if _, err := MarshalJSONWithLimit(value, 1024); err == nil ||
		!strings.Contains(err.Error(), "unsupported JSON struct") {
		t.Fatalf("reflected struct = %v, want unsupported-struct error", err)
	}
}

// TestJSONPreflightSharesRawTokenBudget charges every embedded RawMessage to
// one aggregate budget rather than accepting many individually dense arrays.
func TestJSONPreflightSharesRawTokenBudget(t *testing.T) {
	fragment := json.RawMessage("[" + strings.Repeat("0,", 89_999) + "0]")
	parts := make([]json.RawMessage, 10)
	for index := range parts {
		parts[index] = fragment
	}
	if _, err := MarshalJSONWithLimit(parts, DefaultMaxRequestBytes); err == nil ||
		!strings.Contains(err.Error(), "complexity limit") {
		t.Fatalf("dense raw JSON fragments = %v, want aggregate token limit", err)
	}
}

// TestJSONPreflightRejectsLargeEmbeddedRawBeforeParsing ensures nested raw
// content is size-checked before any validation or token scan is attempted.
func TestJSONPreflightRejectsLargeEmbeddedRawBeforeParsing(t *testing.T) {
	tooLargeAndInvalid := json.RawMessage(strings.Repeat("x", int(DefaultMaxRequestBytes)+1))
	_, err := MarshalJSONWithLimit(map[string]any{"snapshot": tooLargeAndInvalid}, DefaultMaxRequestBytes)
	if err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("large nested raw JSON = %v, want early size limit", err)
	}
}

// TestDefaultRequestLimit preserves a finite JSON budget for direct executor
// users as well as callers through the root SDK configuration.
func TestDefaultRequestLimit(t *testing.T) {
	executor := New(Config{})
	if executor.config.MaxRequestBytes != DefaultMaxRequestBytes {
		t.Fatalf("default JSON limit = %d, want %d", executor.config.MaxRequestBytes, DefaultMaxRequestBytes)
	}
}

// arbitraryMarshaler proves that preflight does not invoke unknown methods
// that can generate output unrelated to their resident fields.
type arbitraryMarshaler struct {
	calls *atomic.Int32
}

type arbitraryByte uint8
type plainByte uint8

var arbitraryByteCalls atomic.Int32

// MarshalJSON records whether the defined byte's pointer method ran.
func (*arbitraryByte) MarshalJSON() ([]byte, error) {
	arbitraryByteCalls.Add(1)
	return []byte(`"byte"`), nil
}

// MarshalJSON records whether the test's deliberately untrusted encoder ran.
func (value arbitraryMarshaler) MarshalJSON() ([]byte, error) {
	value.calls.Add(1)
	return []byte(`{"value":"ok"}`), nil
}
