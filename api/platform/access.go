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
	response, err := read[ScopesResult](ctx, c, "/private/scopes", true, options)
	return validatePlatformResult(response, err, validScopes(response.Result, response.RawResult), "invalid scopes result")
}

// Usage reads the current credential's quotas, recorded usage, and estimated billing.
func (c *Client) Usage(ctx context.Context, options ...api.RequestOptions) (api.Response[UsageSummary], error) {
	response, err := read[UsageSummary](ctx, c, "/private/usage", true, options)
	return validatePlatformResult(response, err, validUsage(response.Result, response.RawResult), "invalid usage result")
}

// ClientHealth reads diagnostic status for the current client integration.
func (c *Client) ClientHealth(ctx context.Context, options ...api.RequestOptions) (api.Response[ClientHealthResult], error) {
	response, err := read[ClientHealthResult](ctx, c, "/private/health/client", true, options)
	return validatePlatformResult(response, err, validClientHealth(response.Result, response.RawResult), "invalid client health result")
}

// validScopes allows an empty catalog while requiring a usable identity and
// risk classification for each advertised scope. False grantability is valid.
func validScopes(result ScopesResult, raw json.RawMessage) bool {
	if result.Scopes == nil {
		return false
	}
	var fields struct {
		Scopes []json.RawMessage `json:"scopes"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields.Scopes) != len(result.Scopes) {
		return false
	}
	for index, scope := range result.Scopes {
		if _, ok := requiredJSONFields(fields.Scopes[index],
			"scope", "group", "title", "description", "risk", "grantable", "endpoints"); !ok {
			return false
		}
		if scope.Scope == "" || scope.Group == "" || scope.Title == "" ||
			scope.Risk == "" || scope.Endpoints == nil {
			return false
		}
	}
	return true
}

// validUsage distinguishes an absent summary from the explicit null token
// response returned when no personal access token is available. Existing token
// summaries must retain exact billing strings and all three usage periods.
func validUsage(result UsageSummary, raw json.RawMessage) bool {
	fields, ok := requiredJSONFields(raw, "api_token", "quota", "billing", "usage")
	if !ok || result.Usage == nil {
		return false
	}
	if result.Token == nil {
		return result.Quota == nil && result.Billing == nil
	}
	if _, ok := requiredJSONFields(fields["api_token"],
		"id", "name", "status", "plan", "billable"); !ok {
		return false
	}
	quotaFields, ok := requiredJSONFields(fields["quota"], "day", "month")
	if !ok {
		return false
	}
	for _, period := range []string{"day", "month"} {
		if _, ok := requiredJSONFields(quotaFields[period],
			"limit", "used", "remaining", "resets_at"); !ok {
			return false
		}
	}
	if _, ok := requiredJSONFields(fields["billing"],
		"currency", "unit_price", "billable_units", "estimated_amount"); !ok {
		return false
	}
	usageFields, ok := requiredJSONFields(fields["usage"], "hour", "day", "month")
	if !ok {
		return false
	}
	for _, period := range []string{"hour", "day", "month"} {
		if _, ok := requiredJSONFields(usageFields[period],
			"requests", "errors", "billable_units", "total_duration_ms"); !ok {
			return false
		}
	}
	if result.Token.ID <= 0 || result.Token.Status == "" || result.Token.Plan == "" ||
		result.Quota == nil || result.Billing == nil ||
		result.Quota.Day.ResetsAt == "" || result.Quota.Month.ResetsAt == "" ||
		result.Billing.Currency == "" || result.Billing.UnitPrice == "" ||
		result.Billing.EstimatedAmount == "" {
		return false
	}
	for _, period := range []string{"hour", "day", "month"} {
		if _, exists := result.Usage[period]; !exists {
			return false
		}
	}
	return true
}

// validClientHealth enforces the diagnostic envelope while retaining future
// fields and the documented nullable token, quota and security projections.
func validClientHealth(result ClientHealthResult, raw json.RawMessage) bool {
	health := result.Health
	if health.Version == "" || health.Status == "" || health.Time == "" ||
		!isJSONObject(health.Client) || !isJSONObject(health.Webhooks) ||
		!isJSONObject(health.Contracts) {
		return false
	}
	fields, ok := requiredJSONFields(raw, "health")
	if !ok {
		return false
	}
	_, ok = requiredJSONFields(fields["health"],
		"version", "status", "client", "token", "quota", "security", "webhooks", "contracts", "time")
	return ok
}

// requiredJSONFields confirms that an object contains each documented member.
// Presence is checked separately from value so false, zero and null stay valid.
func requiredJSONFields(raw json.RawMessage, names ...string) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, false
	}
	for _, name := range names {
		if _, exists := fields[name]; !exists {
			return nil, false
		}
	}
	return fields, true
}
