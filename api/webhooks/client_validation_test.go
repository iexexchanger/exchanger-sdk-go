package webhooks

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// TestSecretWritesRejectIncompleteReceipts checks that a successful HTTP write
// cannot conceal the only copy of a newly issued webhook signing secret.
func TestSecretWritesRejectIncompleteReceipts(t *testing.T) {
	operations := []struct {
		name   string
		status int
		call   func(context.Context, *Client) error
	}{
		{
			name: "create", status: http.StatusCreated,
			call: func(ctx context.Context, client *Client) error {
				_, err := client.Create(ctx, CreateRequest{
					Name: "test", URL: "https://receiver.example.test/hook", Events: []string{"order.status_changed"},
				}, api.RequestOptions{IdempotencyKey: "sdk-webhook-create-test"})
				return err
			},
		},
		{
			name: "rotate", status: http.StatusOK,
			call: func(ctx context.Context, client *Client) error {
				_, err := client.RotateSecret(ctx, "endpoint-123", api.RequestOptions{IdempotencyKey: "sdk-webhook-rotate-test"})
				return err
			},
		},
	}
	results := []struct {
		name   string
		result string
	}{
		{name: "missing endpoint", result: `{}`},
		{name: "missing secret", result: `{"endpoint":{"id":"endpoint-123"}}`},
		{name: "empty secret", result: `{"endpoint":{"id":"endpoint-123","secret":""}}`},
		{name: "missing identifier", result: `{"endpoint":{"secret":"synthetic-webhook-secret"}}`},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			for _, result := range results {
				t.Run(result.name, func(t *testing.T) {
					client := endpointTestClient(t, operation.status, result.result)
					err := operation.call(t.Context(), client)
					protocolError, ok := errors.AsType[*api.ProtocolError](err)
					if !ok || protocolError.Reason != "invalid webhook secret receipt" ||
						protocolError.Metadata.HTTPStatus != operation.status ||
						protocolError.Metadata.RequestID != "webhook-request" {
						t.Fatalf("error = %#v, want invalid secret receipt with response metadata", err)
					}
				})
			}
		})
	}
}

// TestSecretWritesAcceptCompleteReceipts confirms both operations retain the
// one-time secret when the server provides its documented receipt.
func TestSecretWritesAcceptCompleteReceipts(t *testing.T) {
	result := `{"endpoint":{"id":"endpoint-123","url":"https://receiver.example.test/hook","events":[],"status":"active","signing_algorithm":"hmac-sha256-v2","payload_version":"v2","secret":"synthetic-webhook-secret"}}`
	create := endpointTestClient(t, http.StatusCreated, result)
	created, err := create.Create(t.Context(), CreateRequest{
		Name: "test", URL: "https://receiver.example.test/hook", Events: []string{"order.status_changed"},
	})
	if err != nil || created.Result.Endpoint.Secret == nil || *created.Result.Endpoint.Secret != "synthetic-webhook-secret" {
		t.Fatalf("valid webhook create receipt was lost: result=%#v, error=%v", created.Result, err)
	}

	rotate := endpointTestClient(t, http.StatusOK, result)
	rotated, err := rotate.RotateSecret(t.Context(), "endpoint-123")
	if err != nil || rotated.Result.Endpoint.Secret == nil || *rotated.Result.Endpoint.Secret != "synthetic-webhook-secret" {
		t.Fatalf("valid webhook rotate receipt was lost: result=%#v, error=%v", rotated.Result, err)
	}
}

// endpointTestClient serves one synthetic webhook response over the real HTTP
// executor so receipt validation includes envelope decoding and metadata.
func endpointTestClient(t *testing.T, status int, result string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"webhook-request","correlation_id":"webhook-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result)
		if err != nil {
			t.Errorf("write webhook receipt: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return New(httpclient.New(httpclient.Config{
		Origin: *origin, Token: "synthetic-token", Secret: "synthetic-secret", Timeout: 5 * time.Second,
	}))
}
