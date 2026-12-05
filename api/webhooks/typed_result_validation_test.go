package webhooks

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

const validEndpointJSON = `{"id":"endpoint-123","url":"https://receiver.example.test/hook","events":[],"status":"active","signing_algorithm":"hmac-sha256-v2","payload_version":"v2"}`
const validEventJSON = `{"id":"event-123","type":"order.status_changed","status":"queued","payload":{"payload_version":"v2"},"deliveries_count":0}`
const validDeliveryJSON = `{"id":"delivery-123","status":"queued","attempt":0,"endpoint":null,"event":null,"payload_version":"v2","signature_version":"v2","retry_blocked_reason":null}`

// TestWebhookTypedResultsRejectMissingResources verifies that each endpoint
// rejects a malformed 2xx result instead of returning a zero-value resource.
func TestWebhookTypedResultsRejectMissingResources(t *testing.T) {
	operations := []struct {
		name   string
		status int
		reason string
		call   func(context.Context, *Client) error
	}{
		{"list", http.StatusOK, "invalid webhook list result", func(ctx context.Context, client *Client) error {
			_, err := client.List(ctx)
			return err
		}},
		{"get", http.StatusOK, "invalid webhook endpoint result", func(ctx context.Context, client *Client) error {
			_, err := client.Get(ctx, "endpoint-123")
			return err
		}},
		{"update", http.StatusOK, "invalid webhook endpoint result", func(ctx context.Context, client *Client) error {
			_, err := client.Update(ctx, "endpoint-123", UpdateRequest{})
			return err
		}},
		{"delete", http.StatusOK, "invalid webhook delete result", func(ctx context.Context, client *Client) error {
			_, err := client.Delete(ctx, "endpoint-123")
			return err
		}},
		{"test event", http.StatusCreated, "invalid webhook test result", func(ctx context.Context, client *Client) error {
			_, err := client.Test(ctx, nil)
			return err
		}},
		{"list events", http.StatusOK, "invalid webhook events result", func(ctx context.Context, client *Client) error {
			_, err := client.ListEvents(ctx, nil)
			return err
		}},
		{"get event", http.StatusOK, "invalid webhook event result", func(ctx context.Context, client *Client) error {
			_, err := client.GetEvent(ctx, "event-123")
			return err
		}},
		{"list deliveries", http.StatusOK, "invalid webhook deliveries result", func(ctx context.Context, client *Client) error {
			_, err := client.ListDeliveries(ctx, nil)
			return err
		}},
		{"get delivery", http.StatusOK, "invalid webhook delivery result", func(ctx context.Context, client *Client) error {
			_, err := client.GetDelivery(ctx, "delivery-123")
			return err
		}},
		{"retry delivery", http.StatusOK, "invalid webhook delivery result", func(ctx context.Context, client *Client) error {
			_, err := client.RetryDelivery(ctx, "delivery-123")
			return err
		}},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			client := endpointTestClient(t, operation.status, `{}`)
			err := operation.call(t.Context(), client)
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != operation.reason ||
				protocolError.Metadata.HTTPStatus != operation.status ||
				protocolError.Metadata.RequestID != "webhook-request" {
				t.Fatalf("error = %#v, want %s with response metadata", err, operation.reason)
			}
		})
	}
}

// TestWebhookTypedResultsPreserveValidEmptyCollections verifies that no
// endpoints, events or deliveries is a valid response when their arrays exist.
func TestWebhookTypedResultsPreserveValidEmptyCollections(t *testing.T) {
	results := []struct {
		name   string
		result string
		call   func(context.Context, *Client) error
	}{
		{"empty subscriptions", `{"endpoints":[],"events":[],"limits":{}}`, func(ctx context.Context, client *Client) error {
			_, err := client.List(ctx)
			return err
		}},
		{"empty events", `{"events":[]}`, func(ctx context.Context, client *Client) error {
			_, err := client.ListEvents(ctx, nil)
			return err
		}},
		{"event page", `{"events":[` + validEventJSON + `]}`, func(ctx context.Context, client *Client) error {
			_, err := client.ListEvents(ctx, nil)
			return err
		}},
		{"empty deliveries", `{"deliveries":[]}`, func(ctx context.Context, client *Client) error {
			_, err := client.ListDeliveries(ctx, nil)
			return err
		}},
		{"delivery page", `{"deliveries":[` + validDeliveryJSON + `]}`, func(ctx context.Context, client *Client) error {
			_, err := client.ListDeliveries(ctx, nil)
			return err
		}},
		{"test without deliveries", `{"event":{"id":"event-123","type":"api.test","status":"queued"},"deliveries":[]}`, func(ctx context.Context, client *Client) error {
			_, err := client.Test(ctx, nil)
			return err
		}},
		{"endpoint", `{"endpoint":` + validEndpointJSON + `}`, func(ctx context.Context, client *Client) error {
			_, err := client.Get(ctx, "endpoint-123")
			return err
		}},
		{"delete", `{"id":"endpoint-123","deleted":true}`, func(ctx context.Context, client *Client) error {
			_, err := client.Delete(ctx, "endpoint-123")
			return err
		}},
		{"event", `{"event":` + validEventJSON + `}`, func(ctx context.Context, client *Client) error {
			_, err := client.GetEvent(ctx, "event-123")
			return err
		}},
		{"delivery", `{"delivery":` + validDeliveryJSON + `}`, func(ctx context.Context, client *Client) error {
			_, err := client.GetDelivery(ctx, "delivery-123")
			return err
		}},
	}

	for _, result := range results {
		t.Run(result.name, func(t *testing.T) {
			client := endpointTestClient(t, http.StatusOK, result.result)
			if err := result.call(t.Context(), client); err != nil {
				t.Fatalf("valid webhook response rejected: %v", err)
			}
		})
	}
}

// TestWebhookListsRejectIncompleteMembers ensures malformed list entries do
// not escape validation merely because the collection wrapper exists.
func TestWebhookListsRejectIncompleteMembers(t *testing.T) {
	results := []struct {
		name   string
		result string
		call   func(context.Context, *Client) error
	}{
		{"endpoint", `{"endpoints":[{}],"events":[],"limits":{}}`, func(ctx context.Context, client *Client) error {
			_, err := client.List(ctx)
			return err
		}},
		{"event", `{"events":[{"id":"event-123"}]}`, func(ctx context.Context, client *Client) error {
			_, err := client.ListEvents(ctx, nil)
			return err
		}},
		{"delivery", `{"deliveries":[{"id":"delivery-123"}]}`, func(ctx context.Context, client *Client) error {
			_, err := client.ListDeliveries(ctx, nil)
			return err
		}},
	}
	for _, result := range results {
		t.Run(result.name, func(t *testing.T) {
			client := endpointTestClient(t, http.StatusOK, result.result)
			if err := result.call(t.Context(), client); err == nil {
				t.Fatal("incomplete collection member was accepted")
			}
		})
	}
}
