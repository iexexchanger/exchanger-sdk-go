// Package partner exposes partner statistics, accruals, and payouts.
package partner

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Client operates on the referral program and payouts of the current API client.
type Client struct {
	executor *httpclient.Executor
}

// Format writes a constant diagnostic for verbs delegated by fmt, preventing
// traversal of the executor and disclosure of API credentials.
func (Client) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "exchanger partner client")
}

// New connects partner operations to the SDK's internal HTTP executor.
// Applications obtain the service from exchanger.Client.Partner.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// read sends a signed partner GET and preserves the supplied pagination query.
// A paginated list passes the documented page limit; other results leave it zero.
func read[T any](ctx context.Context, client *Client, path string, query api.Query, options []api.RequestOptions, maxResultItems int64) (api.Response[T], error) {
	return httpclient.Do[T](ctx, client.executor, httpclient.Request{
		Method:         http.MethodGet,
		Path:           path,
		Signed:         true,
		Query:          query,
		Options:        api.ResolveOptions(options...),
		MaxResultItems: maxResultItems,
	})
}

// Profile reads the referral link, program, balance, and statistics for the
// current partner. Missing identity or exact money fields yield a protocol error.
func (c *Client) Profile(ctx context.Context, options ...api.RequestOptions) (api.Response[ProfileResult], error) {
	response, err := read[ProfileResult](ctx, c, "/private/partner", nil, options, 0)
	if err != nil {
		return response, err
	}
	if response.Result.Partner.ID <= 0 || !validStatisticsResult(response.Result.StatisticsResult) {
		return api.Response[ProfileResult]{}, &api.ProtocolError{
			Reason: "invalid partner profile result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// Statistics reads the balance and aggregated referral program counters. It
// rejects an incomplete balance or exact money total as a protocol error.
func (c *Client) Statistics(ctx context.Context, options ...api.RequestOptions) (api.Response[StatisticsResult], error) {
	response, err := read[StatisticsResult](ctx, c, "/private/partner/statistics", nil, options, 0)
	if err != nil {
		return response, err
	}
	if !validStatisticsResult(response.Result) {
		return api.Response[StatisticsResult]{}, &api.ProtocolError{
			Reason: "invalid partner statistics result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// validStatisticsResult checks the exact money fields required for balance
// and aggregate reporting. A currency code may be empty during the server's
// balance fallback, and zero monetary values are represented as "0".
func validStatisticsResult(result StatisticsResult) bool {
	return result.Balance.Available != "" && result.Balance.Hold != "" &&
		result.Statistics.Exchanges.TotalBonus != "" && result.Statistics.Exchanges.AverageBonus != "" &&
		result.Statistics.Payouts.PaidAmount != "" && result.Statistics.Payouts.PendingAmount != "" &&
		result.Statistics.Ledger.ReferralTotalEarned != "" &&
		result.Statistics.Ledger.ReferralTotalWithdrawn != "" &&
		result.Statistics.Ledger.TotalEarned != "" && result.Statistics.Ledger.TotalWithdrawn != ""
}

// Referrals lists referred clients with optional filters and pagination. A
// missing client is valid for a historical relationship; a present client
// must retain its stable identifier.
func (c *Client) Referrals(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Referral], error) {
	response, err := read[[]Referral](ctx, c, "/private/partner/referrals", query, options, httpclient.MaxPageItems)
	if err != nil {
		return response, err
	}
	for _, referral := range response.Result {
		if referral.ID <= 0 || (referral.Client != nil && referral.Client.ID <= 0) {
			return api.Response[[]Referral]{}, &api.ProtocolError{
				Reason: "invalid partner referrals result", Metadata: response.Metadata,
			}
		}
	}
	return response, nil
}

// Exchanges lists exchange accruals and reversals with optional filters and
// pagination. Hidden orders and missing historical clients remain nullable.
func (c *Client) Exchanges(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Exchange], error) {
	response, err := read[[]Exchange](ctx, c, "/private/partner/exchanges", query, options, httpclient.MaxPageItems)
	if err != nil {
		return response, err
	}
	for _, exchange := range response.Result {
		if exchange.ID <= 0 || exchange.Status == "" ||
			exchange.Bonus.Amount == "" || exchange.Bonus.Percent == "" ||
			(exchange.Order != nil && (exchange.Order.ID <= 0 || exchange.Order.PublicID == "" ||
				exchange.Order.AmountIn == "" || exchange.Order.AmountOut == "")) ||
			(exchange.Client != nil && exchange.Client.ID <= 0) {
			return api.Response[[]Exchange]{}, &api.ProtocolError{
				Reason: "invalid partner exchanges result", Metadata: response.Metadata,
			}
		}
	}
	return response, nil
}
