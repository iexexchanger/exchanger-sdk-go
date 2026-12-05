package exchanger_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
)

// TestOpaquePathIDsRejectOversizeInputsLocally verifies that every path
// builder family rejects untrusted identifiers before transport dispatch.
func TestOpaquePathIDsRejectOversizeInputsLocally(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		response.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	client := localClient(t, server.URL, nil)
	oversizedID := strings.Repeat("%", 2<<20)

	tests := []struct {
		name string
		call func(string) error
	}{
		{"public contract", func(id string) error { _, err := client.Platform().PublicContract(t.Context(), id); return err }},
		{"signed schema", func(id string) error { _, err := client.Platform().Schema(t.Context(), id); return err }},
		{"order", func(id string) error { _, err := client.Orders().Get(t.Context(), id); return err }},
		{"order receipt", func(id string) error { _, err := client.Orders().Receipts(t.Context(), id, nil); return err }},
		{"order verification", func(id string) error { _, err := client.Verification().OrderRequirements(t.Context(), id); return err }},
		{"identity verification", func(id string) error { _, err := client.Verification().Identity(t.Context(), id); return err }},
		{"card verification", func(id string) error { _, err := client.Verification().Card(t.Context(), id); return err }},
		{"upload intent", func(id string) error { _, err := client.Verification().UploadIntent(t.Context(), id); return err }},
		{"webhook endpoint", func(id string) error { _, err := client.Webhooks().Get(t.Context(), id); return err }},
		{"webhook event", func(id string) error { _, err := client.Webhooks().GetEvent(t.Context(), id); return err }},
		{"webhook delivery", func(id string) error { _, err := client.Webhooks().GetDelivery(t.Context(), id); return err }},
		{"route field group", func(id string) error {
			_, err := client.Exchange().UploadFieldFile(t.Context(), 1, exchange.FieldGroup(id), 2, api.Upload{})
			return err
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.call(oversizedID)
			var requestError *api.RequestError
			if !errors.As(err, &requestError) || requestError.Reason != "request path segment exceeds the size limit" {
				t.Fatalf("error = %v, want local path size error", err)
			}
		})
	}
	if requests.Load() != 0 {
		t.Fatalf("oversized identifiers sent %d HTTP requests", requests.Load())
	}
}
