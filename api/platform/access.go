package platform

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// Scope describes a grantable API permission and the endpoints it covers.
type Scope struct {
	Scope       string   `json:"scope"`
	Group       string   `json:"group"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Risk        string   `json:"risk"`
	Grantable   bool     `json:"grantable"`
	Endpoints   []string `json:"endpoints"`
}

// ScopesResult contains the available API scope definitions.
type ScopesResult struct {
	Scopes []Scope `json:"scopes"`
}

// UsageToken identifies the current API credential and its billing policy.
type UsageToken struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Plan     string `json:"plan"`
	Billable bool   `json:"billable"`
}

// UsagePeriod reports quota consumption and reset time for one interval.
// A nil limit or remaining count indicates that the applicable limit is absent.
type UsagePeriod struct {
	Limit     *int64 `json:"limit"`
	Used      int64  `json:"used"`
	Remaining *int64 `json:"remaining"`
	ResetsAt  string `json:"resets_at"`
}

// UsageQuota contains the daily and monthly limits for the credential.
type UsageQuota struct {
	Day   UsagePeriod `json:"day"`
	Month UsagePeriod `json:"month"`
}

// BillingSummary reports any estimated charges as exact decimal strings.
type BillingSummary struct {
	Currency        string `json:"currency"`
	UnitPrice       string `json:"unit_price"`
	BillableUnits   int64  `json:"billable_units"`
	EstimatedAmount string `json:"estimated_amount"`
}

// UsageTotals contains cumulative counters for one server-defined time interval.
type UsageTotals struct {
	Requests        int64 `json:"requests"`
	Errors          int64 `json:"errors"`
	BillableUnits   int64 `json:"billable_units"`
	TotalDurationMS int64 `json:"total_duration_ms"`
}

// UsagePeriods maps server-defined intervals to request counters.
// A legacy empty array is exposed as an empty set of intervals.
type UsagePeriods map[string]UsageTotals

// UnmarshalJSON accepts both the typed interval map and the legacy empty array.
func (p *UsagePeriods) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var values []json.RawMessage
		if err := json.Unmarshal(trimmed, &values); err != nil {
			return err
		}
		if len(values) == 0 {
			*p = make(UsagePeriods)
			return nil
		}
	}

	type periods UsagePeriods
	return json.Unmarshal(trimmed, (*periods)(p))
}

// UsageSummary reports credential identity, quota, billing, and request counts.
type UsageSummary struct {
	Token   *UsageToken     `json:"api_token"`
	Quota   *UsageQuota     `json:"quota"`
	Billing *BillingSummary `json:"billing"`
	Usage   UsagePeriods    `json:"usage"`
}

// ClientAPIHealth reports the status and diagnostic components of a client integration.
// Open diagnostic objects retain their exact JSON shape and future fields.
type ClientAPIHealth struct {
	Version   string          `json:"version"`
	Status    string          `json:"status"`
	Client    json.RawMessage `json:"client"`
	Token     json.RawMessage `json:"token"`
	Security  json.RawMessage `json:"security"`
	Quota     *UsageQuota     `json:"quota"`
	Webhooks  json.RawMessage `json:"webhooks"`
	Contracts json.RawMessage `json:"contracts"`
	Time      string          `json:"time"`
}

// ClientHealthResult contains the current integration health report.
type ClientHealthResult struct {
	Health ClientAPIHealth `json:"health"`
}

// Scopes reads permission definitions and their risk information for the current client.
func (c *Client) Scopes(ctx context.Context, options ...api.RequestOptions) (api.Response[ScopesResult], error) {
	return read[ScopesResult](ctx, c, "/private/scopes", true, options)
}

// Usage reads the current credential's quotas, recorded usage, and estimated billing.
func (c *Client) Usage(ctx context.Context, options ...api.RequestOptions) (api.Response[UsageSummary], error) {
	return read[UsageSummary](ctx, c, "/private/usage", true, options)
}

// ClientHealth reads diagnostic status for the current client integration.
func (c *Client) ClientHealth(ctx context.Context, options ...api.RequestOptions) (api.Response[ClientHealthResult], error) {
	return read[ClientHealthResult](ctx, c, "/private/health/client", true, options)
}
