package api

import (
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
