package exchanger

import (
	"encoding/json"
)

// Ping confirms which installation answered a health check.
//
// Compare the reported server time with the application clock when diagnosing
// timestamp errors.
type Ping struct {
	Status   string `json:"status"`
	SiteName string `json:"site_name"`
	Time     string `json:"time"`
}

// ClientAPIHealth summarizes the operational checks for an authenticated
// integration.
//
// Inspect individual sections when the overall status reports a problem.
type ClientAPIHealth struct {
	Version   string          `json:"version"`
	Status    string          `json:"status"`
	Client    json.RawMessage `json:"client"`
	Token     json.RawMessage `json:"token"`
	Security  json.RawMessage `json:"security"`
	Quota     json.RawMessage `json:"quota"`
	Webhooks  json.RawMessage `json:"webhooks"`
	Contracts json.RawMessage `json:"contracts"`
	Time      string          `json:"time"`
}

// HealthReport captures the authenticated installation checks for this request.
//
// Distinguish token restrictions from broader service availability.
type HealthReport struct {
	Health ClientAPIHealth `json:"health"`
}

// APIScope describes one permission, its risk classification and the endpoints it
// covers.
//
// Listing a scope does not grant it to the current token.
type APIScope struct {
	Scope       string   `json:"scope"`
	Group       string   `json:"group"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Risk        string   `json:"risk"`
	Grantable   bool     `json:"grantable"`
	Endpoints   []string `json:"endpoints"`
}

// ScopeList describes the permissions the installation exposes through the API.
//
// Compare required operation scopes with the current credential's grants.
type ScopeList struct {
	Scopes []APIScope `json:"scopes"`
}

// UsageSummaryAPIToken identifies the token and plan to which the usage figures
// apply.
//
// Use the billable flag when interpreting the cost estimate.
type UsageSummaryAPIToken struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Plan     string `json:"plan"`
	Billable bool   `json:"billable"`
}

// UsagePeriod tracks requests against one quota window.
//
// The reset time identifies when a fresh allowance may become available.
type UsagePeriod struct {
	Limit     *int64 `json:"limit"`
	Used      int64  `json:"used"`
	Remaining *int64 `json:"remaining"`
	ResetsAt  string `json:"resets_at"`
}

// UsageSummaryQuota groups the daily and monthly request allowances.
//
// Check both windows because each can limit additional work independently.
type UsageSummaryQuota struct {
	Day   UsagePeriod `json:"day"`
	Month UsagePeriod `json:"month"`
}

// UsageSummaryBilling estimates current charges from billable units and their
// price.
//
// Preserve the reported currency and exact decimal values when displaying this
// estimate.
type UsageSummaryBilling struct {
	Currency        string `json:"currency"`
	UnitPrice       string `json:"unit_price"`
	BillableUnits   int64  `json:"billable_units"`
	EstimatedAmount string `json:"estimated_amount"`
}

// UsageSummaryUsage counts requests, errors and billable units within one
// reporting bucket.
//
// Divide total duration by requests only when the count is positive.
type UsageSummaryUsage struct {
	Requests        int64 `json:"requests"`
	Errors          int64 `json:"errors"`
	BillableUnits   int64 `json:"billable_units"`
	TotalDurationMS int64 `json:"total_duration_ms"`
}

// UsageSummary combines account limits, estimated charges and request totals for
// the active token.
//
// Examine endpoint usage to locate unexpectedly expensive polling.
type UsageSummary struct {
	APIToken *UsageSummaryAPIToken         `json:"api_token"`
	Quota    *UsageSummaryQuota            `json:"quota"`
	Billing  *UsageSummaryBilling          `json:"billing"`
	Usage    Dictionary[UsageSummaryUsage] `json:"usage"`
}
