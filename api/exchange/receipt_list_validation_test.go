package exchange_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
)

// TestReceiptPagesRejectIncompleteResults keeps a missing cursor or receipt
// identity from being mistaken for an exhausted or usable receipt page.
func TestReceiptPagesRejectIncompleteResults(t *testing.T) {
	results := []struct {
		name   string
		result string
	}{
		{"missing page", `{}`},
		{"null receipts", `{"receipts":null,"next_after_id":null}`},
		{"missing cursor", `{"receipts":[]}`},
		{"invalid receipt", `{"receipts":[{}],"next_after_id":null}`},
		{"invalid cursor", `{"receipts":[],"next_after_id":-1}`},
	}
	for _, result := range results {
		t.Run(result.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, result.result)
			})
			_, err := exchange.NewOrders(executor).Receipts(t.Context(), "public-123", nil)
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid receipts result" ||
				protocolError.Metadata.RequestID != "test-request" || protocolError.Metadata.HTTPStatus != http.StatusOK {
				t.Fatalf("error = %#v, want invalid receipt page with response metadata", err)
			}
		})
	}
}

// TestReceiptPagesAllowEmptyAndContinuedResults accepts an empty last page and
// a page with a positive after-ID cursor supplied by the server.
func TestReceiptPagesAllowEmptyAndContinuedResults(t *testing.T) {
	for name, result := range map[string]string{
		"empty page":     `{"receipts":[],"next_after_id":null}`,
		"continued page": `{"receipts":[{"id":12}],"next_after_id":12}`,
	} {
		t.Run(name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, result)
			})
			if _, err := exchange.NewOrders(executor).Receipts(t.Context(), "public-123", nil); err != nil {
				t.Fatalf("valid receipt page rejected: %v", err)
			}
		})
	}
}
