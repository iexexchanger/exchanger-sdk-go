package verification

import (
	"fmt"
	"log/slog"

	"github.com/iexexchanger/exchanger-sdk-go/internal/redact"
)

const redactedCardRequestDiagnostic = "verification.CardRequest{[redacted]}"

// Format omits card number and file references from fmt diagnostics.
func (CardRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedCardRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (CardRequest) GoString() string {
	return redactedCardRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (CardRequest) LogValue() slog.Value {
	return slog.StringValue(redactedCardRequestDiagnostic)
}

const redactedIdentityRequestDiagnostic = "verification.IdentityRequest{[redacted]}"

// Format omits identity fields and file intents from fmt diagnostics.
func (IdentityRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedIdentityRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (IdentityRequest) GoString() string {
	return redactedIdentityRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (IdentityRequest) LogValue() slog.Value {
	return slog.StringValue(redactedIdentityRequestDiagnostic)
}

const redactedOrderRequestDiagnostic = "verification.OrderRequest{[redacted]}"

// Format omits nested identity and card details from fmt diagnostics.
func (OrderRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedOrderRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (OrderRequest) GoString() string {
	return redactedOrderRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (OrderRequest) LogValue() slog.Value {
	return slog.StringValue(redactedOrderRequestDiagnostic)
}

const redactedUploadIntentRequestDiagnostic = "verification.UploadIntentRequest{[redacted]}"

// Format omits resource identifiers from fmt diagnostics.
func (UploadIntentRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedUploadIntentRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (UploadIntentRequest) GoString() string {
	return redactedUploadIntentRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (UploadIntentRequest) LogValue() slog.Value {
	return slog.StringValue(redactedUploadIntentRequestDiagnostic)
}
