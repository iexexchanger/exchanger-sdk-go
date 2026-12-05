package api_test

import (
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestAPIErrorDiagnosticPreservesOrdinaryCodes keeps normal API diagnostics
// familiar while retaining the caller-visible code and localized message.
func TestAPIErrorDiagnosticPreservesOrdinaryCodes(t *testing.T) {
	err := &api.APIError{
		Code: "signature_required", Message: "Требуется подпись",
		Metadata: api.Metadata{HTTPStatus: 401},
	}
	if got, want := err.Error(), "exchanger: API error signature_required (HTTP 401)"; got != want {
		t.Fatalf("error diagnostic = %q, want %q", got, want)
	}
	if err.Code != "signature_required" || err.Message != "Требуется подпись" {
		t.Fatal("error formatting changed the machine code or localized message")
	}
}

// TestAPIErrorDiagnosticEscapesServerControls checks that directly constructed
// errors cannot inject another log line or terminal control sequence.
func TestAPIErrorDiagnosticEscapesServerControls(t *testing.T) {
	code := "temporary_failure\nFORGED\r\t\x1b[31m\u2028\u2029пример"
	err := &api.APIError{Code: code, Metadata: api.Metadata{HTTPStatus: 503}}
	got := err.Error()
	for _, unsafe := range []string{"\n", "\r", "\t", "\x1b", "\u2028", "\u2029"} {
		if strings.Contains(got, unsafe) {
			t.Fatalf("diagnostic contains an unescaped control or separator: %q", got)
		}
	}
	for _, escaped := range []string{`\n`, `\r`, `\t`, `\x1b`, `\u2028`, `\u2029`, "пример"} {
		if !strings.Contains(got, escaped) {
			t.Fatalf("diagnostic omitted escaped control or readable Unicode %q: %q", escaped, got)
		}
	}
	if err.Code != code || !strings.HasSuffix(got, "(HTTP 503)") {
		t.Fatal("diagnostic lost the original code or HTTP status")
	}
}

// TestAPIErrorDiagnosticBoundsServerCode limits formatting work and output
// when a server supplies a code close to the response body byte limit.
func TestAPIErrorDiagnosticBoundsServerCode(t *testing.T) {
	code := strings.Repeat("x", 10_000)
	err := &api.APIError{Code: code, Metadata: api.Metadata{HTTPStatus: 429}}
	got := err.Error()
	if len(got) > 200 || !strings.Contains(got, strings.Repeat("x", 128)+"...") ||
		!strings.HasSuffix(got, "(HTTP 429)") || err.Code != code {
		t.Fatalf("oversized code diagnostic = %q", got)
	}
}
