package exchange

import (
	"fmt"
	"log/slog"

	"github.com/iexexchanger/exchanger-sdk-go/internal/redact"
)

const redactedQuoteRequestDiagnostic = "exchange.QuoteRequest{[redacted]}"

// Format omits route selectors and promotion code from fmt diagnostics.
func (QuoteRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedQuoteRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (QuoteRequest) GoString() string {
	return redactedQuoteRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (QuoteRequest) LogValue() slog.Value {
	return slog.StringValue(redactedQuoteRequestDiagnostic)
}

const redactedOrderRequestDiagnostic = "exchange.OrderRequest{[redacted]}"

// Format omits payment requisites, user fields, and signed snapshot from fmt diagnostics.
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

const redactedConfirmRequestDiagnostic = "exchange.ConfirmRequest{[redacted]}"

// Format omits legacy income code from fmt diagnostics.
func (ConfirmRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedConfirmRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (ConfirmRequest) GoString() string {
	return redactedConfirmRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (ConfirmRequest) LogValue() slog.Value {
	return slog.StringValue(redactedConfirmRequestDiagnostic)
}

const redactedHandoverSelectionDiagnostic = "exchange.HandoverSelection{[redacted]}"

// Format omits handover address from fmt diagnostics.
func (HandoverSelection) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedHandoverSelectionDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (HandoverSelection) GoString() string {
	return redactedHandoverSelectionDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (HandoverSelection) LogValue() slog.Value {
	return slog.StringValue(redactedHandoverSelectionDiagnostic)
}
