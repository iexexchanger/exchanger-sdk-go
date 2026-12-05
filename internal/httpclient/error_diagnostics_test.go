package httpclient

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestProtocolErrorDiagnosticsFromWire verifies that envelope metadata is
// retained for explicit diagnosis but omitted from routine error serialization.
func TestProtocolErrorDiagnosticsFromWire(t *testing.T) {
	const token = "synthetic-wire-token-never-log"
	const customer = "synthetic-wire-customer-never-log"
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Retry-After", customer)
		_, writeError := io.WriteString(writer,
			`{"state":0,"message":"OK","result":{"unexpected":true},`+
				`"meta":{"request_id":"`+token+`","correlation_id":"`+customer+`",`+
				`"timestamp":"2026-12-05T16:13:12Z","filters":{"token":"`+token+`"},`+
				`"summary":{"customer":"`+customer+`"}}}`)
		if writeError != nil {
			t.Error(writeError)
		}
	})
	_, err := Do[int](t.Context(), executor, Request{Method: http.MethodGet, Path: "/public/ping"})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Metadata.RequestID != token ||
		protocolError.Metadata.CorrelationID != customer || protocolError.Metadata.RetryAfter != customer ||
		!strings.Contains(string(protocolError.Metadata.Filters), token) ||
		!strings.Contains(string(protocolError.Metadata.Summary), customer) {
		t.Fatalf("protocol metadata was lost: %#v", err)
	}
	encoded, marshalError := json.Marshal(protocolError)
	if marshalError != nil {
		t.Fatal(marshalError)
	}
	for name, output := range map[string]string{
		"Error": protocolError.Error(), "fmt": fmt.Sprintf("%+v", protocolError), "JSON": string(encoded),
	} {
		if strings.Contains(output, token) || strings.Contains(output, customer) {
			t.Errorf("%s exposed response metadata: %s", name, output)
		}
	}
}
