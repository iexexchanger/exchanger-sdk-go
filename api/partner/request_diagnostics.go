package partner

import (
	"fmt"
	"log/slog"

	"github.com/iexexchanger/exchanger-sdk-go/internal/redact"
)

const redactedPayoutRequestDiagnostic = "partner.PayoutRequest{[redacted]}"

// Format omits wallet address and amount from fmt diagnostics.
func (PayoutRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedPayoutRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (PayoutRequest) GoString() string {
	return redactedPayoutRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (PayoutRequest) LogValue() slog.Value {
	return slog.StringValue(redactedPayoutRequestDiagnostic)
}
