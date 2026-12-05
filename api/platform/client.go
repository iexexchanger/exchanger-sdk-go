// Package platform exposes installation health, scopes, usage, and API contracts.
package platform

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Client reads platform information from an iEXExchanger installation.
type Client struct {
	executor *httpclient.Executor
}

// Format writes a constant diagnostic for verbs delegated by fmt, preventing
// traversal of the executor and disclosure of API credentials.
func (Client) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "exchanger platform client")
}

// New connects the platform operations to the SDK's internal HTTP executor.
// Applications obtain the service from exchanger.Client.Platform.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// read executes a platform GET using the endpoint's authentication policy.
func read[T any](ctx context.Context, client *Client, path string, signed bool, options []api.RequestOptions) (api.Response[T], error) {
	return httpclient.Do[T](ctx, client.executor, httpclient.Request{
		Method:  http.MethodGet,
		Path:    path,
		Signed:  signed,
		Options: api.ResolveOptions(options...),
	})
}
