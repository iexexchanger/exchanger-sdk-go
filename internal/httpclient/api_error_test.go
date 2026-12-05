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

// TestErrorEnvelopeKeepsUnknownCodeWithoutLogInjection verifies that the wire
// decoder preserves an unknown machine code while Error stays single-line.
func TestErrorEnvelopeKeepsUnknownCodeWithoutLogInjection(t *testing.T) {
	code := "future_code\nFORGED\r\x1b[31m"
	encodedCode, err := json.Marshal(code)
	if err != nil {
		t.Fatal(err)
	}
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		_, writeError := io.WriteString(writer,
			`{"state":1,"message":"Временная ошибка","error":{"code":`+string(encodedCode)+`},`+
				`"meta":{"request_id":"error-request","correlation_id":"error-correlation","timestamp":"2026-12-05T16:13:12Z"}}`)
		if writeError != nil {
			t.Error(writeError)
		}
	})
	_, err = Do[struct{}](t.Context(), executor, Request{Method: http.MethodGet, Path: "/public/ping"})
	apiError, ok := errors.AsType[*api.APIError](err)
	if !ok || apiError.Code != code || apiError.Message != "Временная ошибка" ||
		apiError.Metadata.HTTPStatus != http.StatusServiceUnavailable || apiError.Metadata.RequestID != "error-request" {
		t.Fatalf("decoded API error = %#v, want original code and response metadata", err)
	}
	if strings.ContainsAny(apiError.Error(), "\n\r\x1b") || !strings.Contains(apiError.Error(), `\n`) {
		t.Fatalf("API error diagnostic permits log injection: %q", apiError.Error())
	}
}
