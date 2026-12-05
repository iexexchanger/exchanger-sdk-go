package webhooks

import (
	"fmt"
	"log/slog"

	"github.com/iexexchanger/exchanger-sdk-go/internal/redact"
)

const redactedCreateRequestDiagnostic = "webhooks.CreateRequest{[redacted]}"

// Format omits webhook destination URL from fmt diagnostics.
func (CreateRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedCreateRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (CreateRequest) GoString() string {
	return redactedCreateRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (CreateRequest) LogValue() slog.Value {
	return slog.StringValue(redactedCreateRequestDiagnostic)
}

const redactedUpdateRequestDiagnostic = "webhooks.UpdateRequest{[redacted]}"

// Format omits webhook destination URL from fmt diagnostics.
func (UpdateRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedUpdateRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (UpdateRequest) GoString() string {
	return redactedUpdateRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (UpdateRequest) LogValue() slog.Value {
	return slog.StringValue(redactedUpdateRequestDiagnostic)
}

const redactedTestRequestDiagnostic = "webhooks.TestRequest{[redacted]}"

// Format omits sample event payload from fmt diagnostics.
func (TestRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedTestRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (TestRequest) GoString() string {
	return redactedTestRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (TestRequest) LogValue() slog.Value {
	return slog.StringValue(redactedTestRequestDiagnostic)
}
