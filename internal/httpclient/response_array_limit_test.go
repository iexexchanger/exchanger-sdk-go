package httpclient

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestResponseArrayLimitCountsEachArrayIndependently checks the 10,000-item
// boundary without treating nested arrays or escaped punctuation as siblings.
func TestResponseArrayLimitCountsEachArrayIndependently(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		limit int64
		want  bool
	}{
		{name: "empty", raw: `{"items":[]}`, limit: 1, want: true},
		{name: "nested arrays", raw: `{"items":[[],null,["[{},]"]]}`, limit: 3, want: true},
		{name: "nested limit", raw: `{"items":[[],null,["[{},]"]]}`, limit: 2},
		{name: "quoted delimiters", raw: `{"items":["[{},]","\\\"[,]"]}`, limit: 2, want: true},
		{name: "quoted limit", raw: `{"items":["[{},]","\\\"[,]"]}`, limit: 1},
		{name: "nonpositive limit", raw: `[]`, limit: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !json.Valid([]byte(test.raw)) {
				t.Fatal("test fixture is invalid JSON")
			}
			if got := withinJSONResponseArrayLimit([]byte(test.raw), test.limit); got != test.want {
				t.Fatalf("array item limit result = %t, want %t", got, test.want)
			}
		})
	}

	tenThousand := "[" + strings.Repeat("{},", 9_999) + "{}]"
	tenThousandOne := "[" + strings.Repeat("{},", 10_000) + "{}]"
	if !withinJSONResponseArrayLimit([]byte(tenThousand), defaultMaxResponseArrayItems) ||
		withinJSONResponseArrayLimit([]byte(tenThousandOne), defaultMaxResponseArrayItems) {
		t.Fatal("per-array 10,000/10,001 boundary was not enforced")
	}

	// An aggregate cap would reject valid catalogs whose many small arrays
	// together contain more items than any one array.
	smallArray := "[" + strings.Repeat("0,", 999) + "0]"
	var catalog strings.Builder
	catalog.WriteString(`{"groups":[`)
	for index := 0; index < 11; index++ {
		if index > 0 {
			catalog.WriteByte(',')
		}
		catalog.WriteString(smallArray)
	}
	catalog.WriteString(`]}`)
	if !json.Valid([]byte(catalog.String())) ||
		!withinJSONResponseArrayLimit([]byte(catalog.String()), defaultMaxResponseArrayItems) {
		t.Fatal("valid nested catalog exceeded the per-array bound")
	}
}

// TestResponseArrayLimitPrecedesTypedMethods checks a compact methods array
// that would otherwise allocate a wide typed slice before service validation.
func TestResponseArrayLimitPrecedesTypedMethods(t *testing.T) {
	type methodsResult struct {
		Methods []decodingProbe `json:"methods"`
	}

	for _, test := range []struct {
		name       string
		items      int
		limit      int64
		wantDecode int32
	}{
		{name: "default over", items: 10_001, limit: 0},
		{name: "custom exact", items: 10_001, limit: 10_001, wantDecode: 10_001},
		{name: "compact malicious", items: 99_000, limit: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `{"state":0,"message":"OK","result":{"methods":[` +
				strings.Repeat("{},", test.items-1) +
				`{}]},"meta":{"request_id":"methods-request","correlation_id":"methods-request","timestamp":"2026-11-21T18:40:40Z"}}`
			executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("X-Request-Id", "methods-header")
				if _, err := io.WriteString(writer, body); err != nil {
					t.Error(err)
				}
			})
			config := *executor.config
			config.MaxResponseArrayItems = test.limit
			limited := New(config)
			decodedProbeCalls.Store(0)
			response, err := Do[methodsResult](t.Context(), limited, Request{
				Method: http.MethodGet, Path: "/private/partner/payout-methods",
			})
			if test.wantDecode > 0 {
				if err != nil || decodedProbeCalls.Load() != test.wantDecode ||
					response.Metadata.RequestID != "methods-request" {
					t.Fatalf("custom limit: error=%v, typed decodes=%d", err, decodedProbeCalls.Load())
				}
				return
			}
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "API response exceeds the array item limit" ||
				protocolError.Metadata.RequestID != "methods-header" || decodedProbeCalls.Load() != 0 {
				t.Fatalf("wide methods reached typed decoding: error=%#v, calls=%d", err, decodedProbeCalls.Load())
			}
		})
	}
}

// TestMalformedResponseKeepsEnvelopeError leaves ordinary syntax failures to
// the decoder when the malformed response is below its resource budgets.
func TestMalformedResponseKeepsEnvelopeError(t *testing.T) {
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-Request-Id", "malformed-header")
		_, err := io.WriteString(writer, `{"state":0,"message":"OK","result":[0,],"meta":{}}`)
		if err != nil {
			t.Error(err)
		}
	})
	_, err := Do[[]int](t.Context(), executor, Request{Method: http.MethodGet, Path: "/public/catalog"})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "invalid API response envelope" ||
		protocolError.Metadata.RequestID != "malformed-header" {
		t.Fatalf("malformed JSON error = %#v, want envelope error with header metadata", err)
	}
}
