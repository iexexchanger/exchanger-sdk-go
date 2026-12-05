package api_test

import (
	"bytes"
	"encoding/json"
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
