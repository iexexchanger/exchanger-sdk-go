// Package partner exposes partner statistics, accruals, and payouts.
package partner

import (
	"context"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Client operates on the referral program and payouts of the current API client.
type Client struct {
	executor *httpclient.Executor
}

// New connects partner operations to the SDK's internal HTTP executor.
// Applications obtain the service from exchanger.Client.Partner.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// read sends a signed partner GET and preserves the supplied pagination query.
func read[T any](ctx context.Context, client *Client, path string, query api.Query, options []api.RequestOptions) (api.Response[T], error) {
	return httpclient.Do[T](ctx, client.executor, httpclient.Request{
		Method:  http.MethodGet,
		Path:    path,
		Signed:  true,
		Query:   query,
		Options: api.ResolveOptions(options...),
	})
}

// Profile reads the referral link, program, balance, and statistics for the current partner.
func (c *Client) Profile(ctx context.Context, options ...api.RequestOptions) (api.Response[ProfileResult], error) {
	return read[ProfileResult](ctx, c, "/private/partner", nil, options)
}

// Statistics reads the balance and aggregated referral program counters.
func (c *Client) Statistics(ctx context.Context, options ...api.RequestOptions) (api.Response[StatisticsResult], error) {
	return read[StatisticsResult](ctx, c, "/private/partner/statistics", nil, options)
}

// Referrals lists referred clients with optional filters and pagination.
func (c *Client) Referrals(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Referral], error) {
	return read[[]Referral](ctx, c, "/private/partner/referrals", query, options)
}

// Exchanges lists exchange accruals and reversals with optional filters and pagination.
func (c *Client) Exchanges(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Exchange], error) {
	return read[[]Exchange](ctx, c, "/private/partner/exchanges", query, options)
}
