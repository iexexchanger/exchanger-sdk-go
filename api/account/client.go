// Package account exposes the current client profile and reviews.
package account

import (
	"context"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Client performs account operations using the current API integration.
type Client struct {
	executor *httpclient.Executor
}

// New connects account operations to the SDK's internal HTTP executor.
// Applications obtain the service from exchanger.Client.Account.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// Profile returns the authenticated client, order counters, and token summary.
// The server only includes a balance when the token has the balance scope.
func (c *Client) Profile(ctx context.Context, options ...api.RequestOptions) (api.Response[ProfileResult], error) {
	return httpclient.Do[ProfileResult](ctx, c.executor, httpclient.Request{
		Method:  http.MethodGet,
		Path:    "/private/client",
		Signed:  true,
		Options: api.ResolveOptions(options...),
	})
}

// Reviews lists published reviews. Query may carry page or cursor settings and
// filters. Order details are visible only to that order's owner.
func (c *Client) Reviews(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Review], error) {
	return httpclient.Do[[]Review](ctx, c.executor, httpclient.Request{
		Method:  http.MethodGet,
		Path:    "/private/reviews",
		Signed:  true,
		Query:   query,
		Options: api.ResolveOptions(options...),
	})
}

// CreateReview submits a review for an order owned by the current client.
func (c *Client) CreateReview(ctx context.Context, input ReviewRequest, options ...api.RequestOptions) (api.Response[ReviewResult], error) {
	return httpclient.Do[ReviewResult](ctx, c.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    "/private/reviews",
		Signed:  true,
		Body:    input,
		Options: api.ResolveOptions(options...),
	})
}
