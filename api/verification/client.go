// Package verification exposes identity and card verification, including document upload intents.
package verification

import (
	"context"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Client reads verification requirements and submits data for the current integration.
type Client struct {
	executor *httpclient.Executor
}

// New connects verification operations to the SDK's internal HTTP executor.
// Applications obtain the service from exchanger.Client.Verification.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// read sends a signed verification query.
func read[T any](ctx context.Context, client *Client, path string, query api.Query, options []api.RequestOptions) (api.Response[T], error) {
	return httpclient.Do[T](ctx, client.executor, httpclient.Request{
		Method:  http.MethodGet,
		Path:    path,
		Signed:  true,
		Query:   query,
		Options: api.ResolveOptions(options...),
	})
}

// submit sends a signed JSON representation of the verification request.
func submit[T any](ctx context.Context, client *Client, path string, body any, options []api.RequestOptions) (api.Response[T], error) {
	return httpclient.Do[T](ctx, client.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    path,
		Signed:  true,
		Body:    body,
		Options: api.ResolveOptions(options...),
	})
}
