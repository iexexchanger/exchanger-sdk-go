package account

import (
	"fmt"
	"log/slog"

	"github.com/iexexchanger/exchanger-sdk-go/internal/redact"
)

const redactedReviewRequestDiagnostic = "account.ReviewRequest{[redacted]}"

// Format omits review text and order identifiers from fmt diagnostics.
func (ReviewRequest) Format(state fmt.State, verb rune) {
	redact.Format(state, verb, redactedReviewRequestDiagnostic)
}

// GoString returns the same redacted label for Go-syntax diagnostics.
func (ReviewRequest) GoString() string {
	return redactedReviewRequestDiagnostic
}

// LogValue prevents structured logging from traversing request fields.
func (ReviewRequest) LogValue() slog.Value {
	return slog.StringValue(redactedReviewRequestDiagnostic)
}
