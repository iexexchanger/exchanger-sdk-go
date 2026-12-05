// Package webhooks manages webhook subscriptions and delivery history, and verifies
// incoming v2 notifications independently of the REST client.
package webhooks

import (
	"context"
	"net/http"
	"net/url"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

const collectionPath = "/private/webhooks"

// Client exposes the private webhook management API.
type Client struct {
	executor *httpclient.Executor
}

// New wires webhook operations to the shared transport. Use the root SDK client
// to obtain this service in application code.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// List returns the integration's endpoints, supported event catalog, and limits.
func (c *Client) List(ctx context.Context, options ...api.RequestOptions) (api.Response[ListResult], error) {
	return send[ListResult](ctx, c, http.MethodGet, collectionPath, nil, nil, options)
}

// Get reads one endpoint. Its signing secret is only available in a creation or rotation receipt.
func (c *Client) Get(ctx context.Context, endpointID string, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	return send[EndpointResult](ctx, c, http.MethodGet, endpointPath(endpointID), nil, nil, options)
}

// Create registers a subscription and returns its one-time signing secret. Supply
// a caller-owned IdempotencyKey to safely recover the same receipt after a timeout.
func (c *Client) Create(ctx context.Context, input CreateRequest, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	return send[EndpointResult](ctx, c, http.MethodPost, collectionPath, nil, input, options)
}

// Update applies the supplied fields to an existing subscription.
func (c *Client) Update(ctx context.Context, endpointID string, input UpdateRequest, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	return send[EndpointResult](ctx, c, http.MethodPatch, endpointPath(endpointID), nil, input, options)
}

// Delete revokes a subscription while keeping its historical deliveries available.
func (c *Client) Delete(ctx context.Context, endpointID string, options ...api.RequestOptions) (api.Response[DeleteResult], error) {
	return send[DeleteResult](ctx, c, http.MethodDelete, endpointPath(endpointID), nil, nil, options)
}

// RotateSecret replaces the endpoint secret. Supply a caller-owned IdempotencyKey
// to recover the same secret after an ambiguous network failure.
func (c *Client) RotateSecret(ctx context.Context, endpointID string, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	return send[EndpointResult](ctx, c, http.MethodPost, endpointPath(endpointID)+"/rotate-secret", nil, nil, options)
}

// Test queues an api.test event with an optional sample event type and endpoint.
// A successful result may contain no deliveries if no subscription matches.
func (c *Client) Test(ctx context.Context, input *TestRequest, options ...api.RequestOptions) (api.Response[TestResult], error) {
	var body any
	if input != nil {
		body = *input
	}

	return send[TestResult](ctx, c, http.MethodPost, collectionPath+"/test", nil, body, options)
}

// ListEvents reads one page of events. Query accepts page or cursor parameters
// and the documented event filters, for example filter[event_type].
func (c *Client) ListEvents(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[EventsResult], error) {
	return send[EventsResult](ctx, c, http.MethodGet, collectionPath+"/events", query, nil, options)
}

// GetEvent reads one event and its associated deliveries.
func (c *Client) GetEvent(ctx context.Context, eventID string, options ...api.RequestOptions) (api.Response[EventResult], error) {
	return send[EventResult](ctx, c, http.MethodGet, collectionPath+"/events/"+url.PathEscape(eventID), nil, nil, options)
}

// ListDeliveries reads one page of deliveries. Query accepts page or cursor
// parameters and the documented delivery filters.
func (c *Client) ListDeliveries(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[DeliveriesResult], error) {
	return send[DeliveriesResult](ctx, c, http.MethodGet, collectionPath+"/deliveries", query, nil, options)
}

// GetDelivery reads one delivery with its recorded attempts.
func (c *Client) GetDelivery(ctx context.Context, deliveryID string, options ...api.RequestOptions) (api.Response[DeliveryResult], error) {
	return send[DeliveryResult](ctx, c, http.MethodGet, deliveryPath(deliveryID), nil, nil, options)
}

// RetryDelivery schedules another attempt when the delivery is eligible. The
// server can return an existing status or reject an archived protocol.
func (c *Client) RetryDelivery(ctx context.Context, deliveryID string, options ...api.RequestOptions) (api.Response[DeliveryResult], error) {
	return send[DeliveryResult](ctx, c, http.MethodPost, deliveryPath(deliveryID)+"/retry", nil, nil, options)
}

// endpointPath places the opaque endpoint identifier in a single path segment.
func endpointPath(id string) string {
	return collectionPath + "/" + url.PathEscape(id)
}

// deliveryPath places the opaque delivery identifier in a single path segment.
func deliveryPath(id string) string {
	return collectionPath + "/deliveries/" + url.PathEscape(id)
}

// send runs a signed request through the same endpoint-independent transport as other services.
func send[T any](ctx context.Context, c *Client, method string, path string, query api.Query, body any, options []api.RequestOptions) (api.Response[T], error) {
	return httpclient.Do[T](ctx, c.executor, httpclient.Request{
		Method:  method,
		Path:    path,
		Signed:  true,
		Query:   query,
		Body:    body,
		Options: api.ResolveOptions(options...),
	})
}
