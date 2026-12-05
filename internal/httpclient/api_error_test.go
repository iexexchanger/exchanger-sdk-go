package httpclient

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestErrorEnvelopeKeepsUnknownCodeWithoutLogInjection verifies that a server
// can supply arbitrary code and message values without entering routine logs.
func TestErrorEnvelopeKeepsUnknownCodeWithoutLogInjection(t *testing.T) {
	code := "synthetic-printable-bearer-never-log\nFORGED\r\x1b[31m"
	message := "synthetic-customer-requisite-never-log"
	encodedCode, err := json.Marshal(code)
	if err != nil {
		t.Fatal(err)
	}
	encodedMessage, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, writeError := io.WriteString(writer,
			`{"state":1,"message":`+string(encodedMessage)+`,"error":{"code":`+string(encodedCode)+`},`+
				`"meta":{"request_id":"error-request","correlation_id":"error-correlation","timestamp":"2026-12-05T16:13:12Z"}}`)
		if writeError != nil {
			t.Error(writeError)
		}
	})
	_, err = Do[struct{}](t.Context(), executor, Request{Method: http.MethodGet, Path: "/public/ping"})
	apiError, ok := errors.AsType[*api.APIError](err)
	if !ok || apiError.Code != code || apiError.Message != message ||
		apiError.Metadata.HTTPStatus != http.StatusServiceUnavailable || apiError.Metadata.RequestID != "error-request" {
		t.Fatalf("decoded API error = %#v, want original code and response metadata", err)
	}
	if strings.Contains(apiError.Error(), "synthetic-printable-bearer-never-log") ||
		strings.Contains(apiError.Error(), message) || strings.ContainsAny(apiError.Error(), "\n\r\x1b") ||
		apiError.Error() != "exchanger: API request failed (HTTP 503)" {
		t.Fatalf("API error diagnostic exposes server text: %q", apiError.Error())
	}
}
