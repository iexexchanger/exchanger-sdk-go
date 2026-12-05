package api

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/iexexchanger/exchanger-sdk-go/internal/redact"
)

const redactedQueryDiagnostic = "api.Query{[redacted]}"

// Format omits filter values from fmt diagnostics.
func (Query) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedQueryDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (Query) GoString() string {
	return redactedQueryDiagnostic
}

// LogValue prevents structured logging from traversing query filters.
func (Query) LogValue() slog.Value {
	return slog.StringValue(redactedQueryDiagnostic)
}

// MarshalJSON omits query filters from diagnostic JSON. Request URL encoding
// uses the Query map directly and does not call this method.
func (Query) MarshalJSON() ([]byte, error) {
	return json.Marshal(redactedQueryDiagnostic)
}

const redactedRequestOptionsDiagnostic = "api.RequestOptions{[redacted]}"

// Format omits idempotency key and correlation identifier from fmt diagnostics.
func (RequestOptions) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedRequestOptionsDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (RequestOptions) GoString() string {
	return redactedRequestOptionsDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (RequestOptions) LogValue() slog.Value {
	return slog.StringValue(redactedRequestOptionsDiagnostic)
}

// MarshalJSON omits header and idempotency values from diagnostic JSON. The
// executor reads the fields directly when constructing the HTTP request.
func (RequestOptions) MarshalJSON() ([]byte, error) {
	return json.Marshal(redactedRequestOptionsDiagnostic)
}

const redactedUploadDiagnostic = "api.Upload{[redacted]}"

// Format omits file content and filename from fmt diagnostics.
func (Upload) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedUploadDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (Upload) GoString() string {
	return redactedUploadDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (Upload) LogValue() slog.Value {
	return slog.StringValue(redactedUploadDiagnostic)
}

// MarshalJSON omits file bytes and metadata from diagnostic JSON. Multipart
// uploads still use the original fields and exact Content bytes.
func (Upload) MarshalJSON() ([]byte, error) {
	return json.Marshal(redactedUploadDiagnostic)
}
