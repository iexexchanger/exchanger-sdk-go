package api_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestAPIErrorDiagnosticKeepsRawFields verifies that applications can inspect
// exact API data while routine error text contains only a numeric HTTP status.
func TestAPIErrorDiagnosticKeepsRawFields(t *testing.T) {
	err := api.APIError{
		Code: "signature_required", Message: "Требуется подпись",
		Metadata: api.Metadata{HTTPStatus: 401},
	}
	if got, want := err.Error(), "exchanger: API request failed (HTTP 401)"; got != want {
		t.Fatalf("error diagnostic = %q, want %q", got, want)
	}
	if err.Code != "signature_required" || err.Message != "Требуется подпись" {
		t.Fatal("error formatting changed the machine code or localized message")
	}
}

// TestAPIErrorDiagnosticsOmitServerText covers printable credential echoes,
// customer text, control characters, and raw metadata across common log paths.
func TestAPIErrorDiagnosticsOmitServerText(t *testing.T) {
	const token = "synthetic-printable-bearer-never-log"
	const customer = "synthetic-customer-requisite-never-log"
	err := api.APIError{
		Code:    token + "\nFORGED\r\x1b[31m\u2028",
		Message: customer,
		Details: json.RawMessage(`{"echo":"` + token + `"}`),
		Metadata: api.Metadata{
			HTTPStatus: 503,
			Filters:    json.RawMessage(`{"customer":"` + customer + `"}`),
		},
	}
	if err.Code == "" || err.Message != customer || !bytes.Contains(err.Details, []byte(token)) {
		t.Fatal("explicit API error fields lost the original server values")
	}

	valueJSON, marshalError := json.Marshal(err)
	if marshalError != nil {
		t.Fatal(marshalError)
	}
	pointerJSON, marshalError := json.Marshal(&err)
	if marshalError != nil {
		t.Fatal(marshalError)
	}
	var logOutput bytes.Buffer
	slog.New(slog.NewJSONHandler(&logOutput, nil)).Info("failed API request",
		"error_value", err, "error_pointer", &err)

	outputs := map[string]string{
		"Error":          err.Error(),
		"JSON value":     string(valueJSON),
		"JSON pointer":   string(pointerJSON),
		"slog":           logOutput.String(),
		"fmt pointer %p": fmt.Sprintf("%p", &err),
		"wrapped error":  fmt.Errorf("%w", &err).Error(),
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%d", "%f", "%s", "%q"} {
		outputs["fmt value "+verb] = fmt.Sprintf(verb, err)
		outputs["fmt pointer "+verb] = fmt.Sprintf(verb, &err)
	}
	for name, output := range outputs {
		if strings.Contains(output, token) || strings.Contains(output, customer) {
			t.Errorf("%s exposed server-controlled text: %s", name, output)
		}
		if name != "slog" && strings.ContainsAny(output, "\n\r\x1b\u2028") {
			t.Errorf("%s exposed server-controlled control characters: %s", name, output)
		}
	}
	if !strings.Contains(err.Error(), "HTTP 503") || len(err.Error()) > 100 {
		t.Fatalf("generic error diagnostic lost its bounded HTTP status: %q", err.Error())
	}
}

// TestProtocolErrorDiagnosticsOmitResponseMetadata preserves explicit tracing
// access while keeping echoed customer data out of routine diagnostics.
func TestProtocolErrorDiagnosticsOmitResponseMetadata(t *testing.T) {
	const token = "synthetic-protocol-token-never-log"
	const customer = "synthetic-protocol-customer-never-log"
	err := api.ProtocolError{
		Reason: token,
		Metadata: api.Metadata{
			HTTPStatus: 502, RequestID: customer, CorrelationID: token,
			Filters:    json.RawMessage(`{"token":"` + token + `"}`),
			Summary:    json.RawMessage(`{"customer":"` + customer + `"}`),
			RetryAfter: customer,
		},
	}
	if err.Reason != token || err.Metadata.RequestID != customer ||
		!bytes.Contains(err.Metadata.Filters, []byte(token)) {
		t.Fatal("explicit protocol error metadata was changed")
	}
	assertErrorDiagnosticsOmitCanaries(t, err, token, customer)
	wrapped := fmt.Errorf("outer: %w", err)
	if strings.Contains(wrapped.Error(), token) || strings.Contains(wrapped.Error(), customer) {
		t.Fatal("wrapping a protocol error value disclosed response metadata")
	}
	if got, want := err.Error(), "exchanger: invalid API response (HTTP 502)"; got != want {
		t.Fatalf("protocol error diagnostic = %q, want %q", got, want)
	}
}

// TestTransportErrorDiagnosticsOmitCause preserves error classification while
// preventing network causes and response metadata from entering routine logs.
func TestTransportErrorDiagnosticsOmitCause(t *testing.T) {
	const token = "synthetic-transport-token-never-log"
	const customer = "synthetic-transport-customer-never-log"
	sentinel := errors.New("synthetic classification")
	cause := fmt.Errorf("transport echoed %s: %w", token, sentinel)
	err := &api.TransportError{
		Err: cause,
		Metadata: api.Metadata{
			HTTPStatus: 502, RequestID: customer, CorrelationID: token,
			Filters:    json.RawMessage(`{"token":"` + token + `"}`),
			Summary:    json.RawMessage(`{"customer":"` + customer + `"}`),
			RetryAfter: customer,
		},
	}
	if !errors.Is(err, sentinel) || err.Unwrap() != cause || err.Metadata.RequestID != customer {
		t.Fatal("transport cause or explicit metadata was lost")
	}
	wrapped := fmt.Errorf("outer: %w", err)
	if !errors.Is(wrapped, sentinel) || strings.Contains(wrapped.Error(), token) ||
		strings.Contains(wrapped.Error(), customer) {
		t.Fatal("wrapping lost transport classification or disclosed response data")
	}
	valueWrapped := fmt.Errorf("outer: %w", *err)
	if !errors.Is(valueWrapped, sentinel) || strings.Contains(valueWrapped.Error(), token) ||
		strings.Contains(valueWrapped.Error(), customer) {
		t.Fatal("wrapping a copied transport error lost classification or disclosed response data")
	}
	var matchedValue api.TransportError
	if !errors.As(valueWrapped, &matchedValue) || matchedValue.Unwrap() != cause {
		t.Fatal("a copied transport error must retain its underlying cause")
	}
	assertErrorDiagnosticsOmitCanaries(t, *err, token, customer)
}

// assertErrorDiagnosticsOmitCanaries covers pointer and value serialization,
// delegated fmt verbs, structured logging, and safe error wrapping.
func assertErrorDiagnosticsOmitCanaries[T any](t *testing.T, value T, canaries ...string) {
	t.Helper()
	encodedValue, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	encodedPointer, err := json.Marshal(&value)
	if err != nil {
		t.Fatal(err)
	}
	var logOutput bytes.Buffer
	slog.New(slog.NewJSONHandler(&logOutput, nil)).Info("SDK error", "value", value, "pointer", &value)
	outputs := map[string]string{
		"JSON value":   string(encodedValue),
		"JSON pointer": string(encodedPointer),
		"slog":         logOutput.String(),
	}
	nested := struct{ Failure T }{Failure: value}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%f", "%t", "%x"} {
		outputs["fmt value "+verb] = fmt.Sprintf(verb, value)
		outputs["fmt pointer "+verb] = fmt.Sprintf(verb, &value)
		if verb == "%v" || verb == "%+v" || verb == "%#v" {
			outputs["fmt nested "+verb] = fmt.Sprintf(verb, nested)
		}
	}
	for name, output := range outputs {
		for _, canary := range canaries {
			if strings.Contains(output, canary) {
				t.Errorf("%s exposed %q: %s", name, canary, output)
			}
		}
	}
}
