package webhooks

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestWrappedWebhookPagesEnforceMax100 checks the documented page maximum on
// both object-shaped webhook list results without changing their result types.
func TestWrappedWebhookPagesEnforceMax100(t *testing.T) {
	operations := []struct {
		name   string
		field  string
		member string
		call   func(context.Context, *Client) (int, error)
	}{
		{
			name: "events", field: "events", member: validEventJSON,
			call: func(ctx context.Context, client *Client) (int, error) {
				response, err := client.ListEvents(ctx, nil)
				return len(response.Result.Events), err
			},
		},
		{
			name: "deliveries", field: "deliveries", member: validDeliveryJSON,
			call: func(ctx context.Context, client *Client) (int, error) {
				response, err := client.ListDeliveries(ctx, nil)
				return len(response.Result.Deliveries), err
			},
		},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			for _, count := range []int{100, 101} {
				name := "exact"
				if count > 100 {
					name = "oversized"
				}
				t.Run(name, func(t *testing.T) {
					page := `{"` + operation.field + `":[` + strings.Repeat(operation.member+",", count-1) + operation.member + `]}`
					client := endpointTestClient(t, http.StatusOK, page)
					got, err := operation.call(t.Context(), client)
					if count == 100 {
						if err != nil || got != count {
							t.Fatalf("exact page length = %d, error = %v, want %d entries", got, err, count)
						}
						return
					}
					protocolError, ok := errors.AsType[*api.ProtocolError](err)
					if !ok || protocolError.Reason != "API result exceeds the page size limit" ||
						protocolError.Metadata.HTTPStatus != http.StatusOK ||
						protocolError.Metadata.RequestID != "webhook-request" {
						t.Fatalf("oversized page error = %#v, want page-size protocol error with metadata", err)
					}
				})
			}
		})
	}
}
