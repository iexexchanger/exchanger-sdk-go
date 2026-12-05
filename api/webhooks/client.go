// Package webhooks manages webhook subscriptions and delivery history, and verifies
// incoming v2 notifications independently of the REST client.
package webhooks

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

const collectionPath = "/private/webhooks"

// Client exposes the private webhook management API.
type Client struct {
	executor *httpclient.Executor
}

// Format keeps diagnostic formatting from traversing the executor and its
// credentials when callers use a verb unsupported by the client type.
func (Client) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "exchanger webhook client")
}

// New wires webhook operations to the shared transport. Use the root SDK client
// to obtain this service in application code.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// List returns the integration's endpoints, supported event catalog, and limits.
func (c *Client) List(ctx context.Context, options ...api.RequestOptions) (api.Response[ListResult], error) {
	response, err := send[ListResult](ctx, c, http.MethodGet, collectionPath, nil, nil, options)
	// The original JSON may contain a credential in an endpoint URL query.
	response.RawResult = nil
	valid := response.Result.Endpoints != nil && response.Result.Events != nil && response.Result.Limits != nil
	for _, endpoint := range response.Result.Endpoints {
		valid = valid && validEndpoint(endpoint)
	}
	return requireWebhookResult(response, err, valid, "invalid webhook list result")
}

// Get reads one endpoint. Its signing secret is only available in a creation or rotation receipt.
func (c *Client) Get(ctx context.Context, endpointID string, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	path, err := endpointPath(endpointID)
	if err != nil {
		return api.Response[EndpointResult]{}, err
	}
	response, err := send[EndpointResult](ctx, c, http.MethodGet, path, nil, nil, options)
	response.RawResult = nil
	return requireWebhookResult(response, err, validEndpoint(response.Result.Endpoint), "invalid webhook endpoint result")
}

// Create registers a subscription and returns its one-time signing secret.
// Supply a caller-owned IdempotencyKey to recover the same receipt after a
// timeout while the server retains its idempotency record. The default retention
// is 24 hours and installations can configure 1–720 hours. After it expires,
// inspect the subscriptions before retrying because a new endpoint may be made.
// The receipt omits RawResult so ordinary diagnostics cannot expose the secret.
func (c *Client) Create(ctx context.Context, input CreateRequest, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	response, err := send[EndpointResult](ctx, c, http.MethodPost, collectionPath, nil, input, options)
	return validateSecretReceipt(response, err)
}

// Update applies the supplied fields to an existing subscription.
func (c *Client) Update(ctx context.Context, endpointID string, input UpdateRequest, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	path, err := endpointPath(endpointID)
	if err != nil {
		return api.Response[EndpointResult]{}, err
	}
	response, err := send[EndpointResult](ctx, c, http.MethodPatch, path, nil, input, options)
	response.RawResult = nil
	return requireWebhookResult(response, err, validEndpoint(response.Result.Endpoint), "invalid webhook endpoint result")
}

// Delete revokes a subscription while keeping its historical deliveries available.
func (c *Client) Delete(ctx context.Context, endpointID string, options ...api.RequestOptions) (api.Response[DeleteResult], error) {
	path, err := endpointPath(endpointID)
	if err != nil {
		return api.Response[DeleteResult]{}, err
	}
	response, err := send[DeleteResult](ctx, c, http.MethodDelete, path, nil, nil, options)
	valid := response.Result.Deleted && response.Result.ID != ""
	return requireWebhookResult(response, err, valid, "invalid webhook delete result")
}

// RotateSecret replaces the endpoint secret. Supply a caller-owned IdempotencyKey
// to recover the same secret after an ambiguous failure within the configured
// retention window. The default is 24 hours, configurable from 1 to 720 hours.
// A later retry can rotate the secret again, so reconcile the endpoint state
// before performing another deliberate rotation.
// The receipt omits RawResult so ordinary diagnostics cannot expose the secret.
func (c *Client) RotateSecret(ctx context.Context, endpointID string, options ...api.RequestOptions) (api.Response[EndpointResult], error) {
	path, err := endpointPath(endpointID)
	if err != nil {
		return api.Response[EndpointResult]{}, err
	}
	response, err := send[EndpointResult](ctx, c, http.MethodPost, path+"/rotate-secret", nil, nil, options)
	return validateSecretReceipt(response, err)
}

// validateSecretReceipt rejects a successful create or rotation response that
// omits the one-time secret or endpoint identity needed for durable recovery.
func validateSecretReceipt(response api.Response[EndpointResult], err error) (api.Response[EndpointResult], error) {
	endpoint := response.Result.Endpoint
	valid := validEndpoint(endpoint) && endpoint.Secret != nil && *endpoint.Secret != ""
	// A malformed success can still carry a live signing secret. Remove the
	// original JSON before either the success or error response is returned.
	response.RawResult = nil
	checked, checkError := requireWebhookResult(response, err, valid, "invalid webhook secret receipt")
	if checkError != nil {
		return checked, checkError
	}
	return checked, nil
}

// Test queues an api.test event with an optional sample event type and endpoint.
// A successful result may contain no deliveries if no subscription matches.
func (c *Client) Test(ctx context.Context, input *TestRequest, options ...api.RequestOptions) (api.Response[TestResult], error) {
	var body any
	if input != nil {
		body = *input
	}

	response, err := send[TestResult](ctx, c, http.MethodPost, collectionPath+"/test", nil, body, options)
	result := response.Result
	valid := result.Event.ID != "" && result.Event.Type != "" && result.Event.Status != "" && result.Deliveries != nil
	for _, delivery := range result.Deliveries {
		valid = valid && delivery.ID != "" && delivery.Status != "" &&
			delivery.PayloadVersion != "" && delivery.SignatureVersion != ""
	}
	return requireWebhookResult(response, err, valid, "invalid webhook test result")
}

// ListEvents reads one page of events. Query accepts page or cursor parameters
// and the documented event filters, for example filter[event_type].
func (c *Client) ListEvents(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[EventsResult], error) {
	response, err := httpclient.Do[EventsResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: collectionPath + "/events", Signed: true,
		Query: query, Options: api.ResolveOptions(options...),
		MaxResultItems: httpclient.MaxPageItems, MaxResultItemsField: "events",
	})
	valid := response.Result.Events != nil
	for _, event := range response.Result.Events {
		valid = valid && validEvent(event)
	}
	return requireWebhookResult(response, err, valid, "invalid webhook events result")
}

// GetEvent reads one event and its associated deliveries.
func (c *Client) GetEvent(ctx context.Context, eventID string, options ...api.RequestOptions) (api.Response[EventResult], error) {
	escapedEvent, err := httpclient.EscapePathSegment(eventID)
	if err != nil {
		return api.Response[EventResult]{}, err
	}
	response, err := send[EventResult](ctx, c, http.MethodGet, collectionPath+"/events/"+escapedEvent, nil, nil, options)
	return requireWebhookResult(response, err, validEvent(response.Result.Event), "invalid webhook event result")
}

// ListDeliveries reads one page of deliveries. Query accepts page or cursor
// parameters and the documented delivery filters.
func (c *Client) ListDeliveries(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[DeliveriesResult], error) {
	response, err := httpclient.Do[DeliveriesResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: collectionPath + "/deliveries", Signed: true,
		Query: query, Options: api.ResolveOptions(options...),
		MaxResultItems: httpclient.MaxPageItems, MaxResultItemsField: "deliveries",
	})
	valid := response.Result.Deliveries != nil
	for _, delivery := range response.Result.Deliveries {
		valid = valid && validDelivery(delivery)
	}
	return requireWebhookResult(response, err, valid, "invalid webhook deliveries result")
}

// GetDelivery reads one delivery with its recorded attempts.
func (c *Client) GetDelivery(ctx context.Context, deliveryID string, options ...api.RequestOptions) (api.Response[DeliveryResult], error) {
	path, err := deliveryPath(deliveryID)
	if err != nil {
		return api.Response[DeliveryResult]{}, err
	}
	response, err := send[DeliveryResult](ctx, c, http.MethodGet, path, nil, nil, options)
	return requireWebhookResult(response, err, validDelivery(response.Result.Delivery), "invalid webhook delivery result")
}

// RetryDelivery schedules another attempt when the delivery is eligible. The
// server can return an existing status or reject an archived protocol.
func (c *Client) RetryDelivery(ctx context.Context, deliveryID string, options ...api.RequestOptions) (api.Response[DeliveryResult], error) {
	path, err := deliveryPath(deliveryID)
	if err != nil {
		return api.Response[DeliveryResult]{}, err
	}
	response, err := send[DeliveryResult](ctx, c, http.MethodPost, path+"/retry", nil, nil, options)
	return requireWebhookResult(response, err, validDelivery(response.Result.Delivery), "invalid webhook delivery result")
}

// validEndpoint checks the stable subscription fields emitted for all endpoint
// reads and writes. An empty events array is allowed for historical records.
func validEndpoint(endpoint Endpoint) bool {
	return endpoint.ID != "" && endpoint.URL != "" && endpoint.Status != "" &&
		endpoint.SigningAlgorithm != "" && endpoint.PayloadVersion != "" && endpoint.Events != nil
}

// validEvent checks the durable identity and compact signed payload available
// for both list entries and a single Delivery Center event.
func validEvent(event Event) bool {
	payload := bytes.TrimSpace(event.Payload)
	return event.ID != "" && event.Type != "" && event.Status != "" &&
		len(payload) > 0 && payload[0] == '{'
}

// validDelivery checks the durable identity and state of a delivery. Legacy
// records may omit the current signature and payload versions.
func validDelivery(delivery Delivery) bool {
	return delivery.ID != "" && delivery.Status != ""
}

// requireWebhookResult preserves HTTP metadata when a successful response
// omits the fields needed to use its typed result safely.
func requireWebhookResult[T any](response api.Response[T], err error, valid bool, reason string) (api.Response[T], error) {
	if err != nil {
		return response, err
	}
	if !valid {
		return api.Response[T]{}, &api.ProtocolError{Reason: reason, Metadata: response.Metadata}
	}
	return response, nil
}

// endpointPath bounds and escapes an opaque endpoint identifier in one path
// segment, returning a request error before escaping an oversized value.
func endpointPath(id string) (string, error) {
	escapedID, err := httpclient.EscapePathSegment(id)
	if err != nil {
		return "", err
	}
	return collectionPath + "/" + escapedID, nil
}

// deliveryPath bounds and escapes an opaque delivery identifier in one path
// segment, returning a request error before escaping an oversized value.
func deliveryPath(id string) (string, error) {
	escapedID, err := httpclient.EscapePathSegment(id)
	if err != nil {
		return "", err
	}
	return collectionPath + "/deliveries/" + escapedID, nil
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
