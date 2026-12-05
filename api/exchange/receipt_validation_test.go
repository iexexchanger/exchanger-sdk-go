package exchange_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
)

// TestAttachReceiptRejectsIncompleteSuccess prevents an empty successful
// response from being mistaken for a durable uploaded receipt.
func TestAttachReceiptRejectsIncompleteSuccess(t *testing.T) {
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "valid receipt", result: `{"receipt":{"id":123}}`, valid: true},
		{name: "empty result", result: `{}`},
		{name: "empty receipt", result: `{"receipt":{}}`},
		{name: "zero identifier", result: `{"receipt":{"id":0}}`},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusCreated, test.result)
			})
			file := api.Upload{Filename: "receipt.png", ContentType: "image/png", Content: []byte("synthetic-receipt")}
			response, err := exchange.NewOrders(executor).AttachReceipt(t.Context(), "public-123", file, "receipt-validation-key")
			if test.valid {
				if err != nil || response.Result.Receipt.ID != 123 {
					t.Fatalf("valid receipt = %#v, error = %v", response, err)
				}
				return
			}
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid receipt result" ||
				protocolError.Metadata.HTTPStatus != http.StatusCreated || protocolError.Metadata.RequestID != "test-request" {
				t.Fatalf("error = %#v, want invalid receipt result with metadata", err)
			}
		})
	}
}
