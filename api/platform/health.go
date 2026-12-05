package platform

import (
	"context"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// PingResult reports whether the API is available and identifies the installation.
type PingResult struct {
	Status   string    `json:"status"`
	SiteName string    `json:"site_name"`
	Time     time.Time `json:"time"`
}

// Ping checks API availability without sending credentials. The context can
// cancel the request and reading of its response.
func (c *Client) Ping(ctx context.Context) (api.Response[PingResult], error) {
	return c.ping(ctx, "/ping", false)
}

// PrivatePing checks the Bearer token and HMAC secret using a newly signed
// request. The context can cancel the request and reading of its response.
func (c *Client) PrivatePing(ctx context.Context) (api.Response[PingResult], error) {
	return c.ping(ctx, "/private/ping", true)
}

// ping validates the result fields shared by the public and private endpoints.
func (c *Client) ping(ctx context.Context, path string, signed bool) (api.Response[PingResult], error) {
	response, err := httpclient.Get[PingResult](ctx, c.executor, path, signed)
	if err != nil {
		return api.Response[PingResult]{}, err
	}
	if response.Result.Status == "" || response.Result.SiteName == "" || response.Result.Time.IsZero() {
		return api.Response[PingResult]{}, &api.ProtocolError{
			Reason: "invalid ping result", Metadata: response.Metadata,
		}
	}
	return response, nil
}
