package exchange

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/verification"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// QuoteRequest selects a route and the amount to give. Supply decimal amounts
// as strings and pass only the selectors needed for the selected route.
type QuoteRequest struct {
	RouteID                  int64          `json:"route_id,omitempty"`
	DirectionID              int64          `json:"direction_id,omitempty"`
	IncomePaymentSystem      int64          `json:"income_payment_system,omitempty"`
	OutcomePaymentSystem     int64          `json:"outcome_payment_system,omitempty"`
	FromCurrencyID           int64          `json:"from_currency_id,omitempty"`
	ToCurrencyID             int64          `json:"to_currency_id,omitempty"`
	From                     string         `json:"from,omitempty"`
	To                       string         `json:"to,omitempty"`
	FromCode                 string         `json:"from_code,omitempty"`
	ToCode                   string         `json:"to_code,omitempty"`
	Amount                   string         `json:"amount,omitempty"`
	IncomeAmount             string         `json:"income_amount,omitempty"`
	CityID                   int64          `json:"city_id,omitempty"`
	TypeRate                 RateMode       `json:"type_rate,omitempty"`
	SelectedFees             *FeeSelection  `json:"selected_fees,omitempty"`
	CheckboxAgreements       map[string]any `json:"checkbox_agreements,omitempty"`
	CardVerificationRequired *bool          `json:"card_verification_required,omitempty"`
	PromoCode                string         `json:"promo_code,omitempty"`

	// Deprecated: Use SelectedFees.
	SelectedFeeType string `json:"selected_fee_type,omitempty"`
	// Deprecated: Use SelectedFees.
	SelectorFees json.RawMessage `json:"selector_fees,omitempty"`
	// Deprecated: Use CheckboxAgreements. The API resolves fee amounts itself.
	CheckboxFees map[string]any `json:"checkbox_fees,omitempty"`
}

// RateMode chooses the fixed or floating rate. The API also accepts the
// equivalent string values "0" and "1" for older integrations.
type RateMode string

const (
	// RateFixed selects the fixed rate.
	RateFixed RateMode = "fixed"
	// RateFloating selects the floating rate.
	RateFloating RateMode = "floating"
)

// SelectedFee identifies one fee option. Omitting Scope lets the API infer it
// from the published route contract.
type SelectedFee struct {
	ID    int64  `json:"id"`
	Scope string `json:"scope,omitempty"`
}

// FeeSelection carries the structured selectors for a quote. LegacyObject is
// available for integrations that still send the older object representation.
type FeeSelection struct {
	Entries      []SelectedFee
	LegacyObject json.RawMessage
}

// MarshalJSON emits the active selection representation as it appears on the wire.
func (f FeeSelection) MarshalJSON() ([]byte, error) {
	if f.LegacyObject != nil {
		legacy := bytes.TrimSpace(f.LegacyObject)
		if f.Entries != nil || len(legacy) == 0 || legacy[0] != '{' || !json.Valid(legacy) {
			return nil, errors.New("exchanger: fee selection must use either typed entries or a valid legacy object")
		}
		return f.LegacyObject, nil
	}
	if f.Entries == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(f.Entries)
}

// FeeOption provides the label and description for a selector returned by the API.
type FeeOption struct {
	SelectedFee
	Name        string `json:"name"`
	Description string `json:"description"`
}

// SelectorFees describes whether a direction accepts one or several fee options.
type SelectorFees struct {
	Mode    string      `json:"mode"`
	Options []FeeOption `json:"options"`
	Title   *string     `json:"title"`
	Text    *string     `json:"text"`
}

// QuoteResult returns the calculated amounts and the signed direction snapshot
// to pass through to preflight and order creation.
type QuoteResult struct {
	Quote    Quote         `json:"quote"`
	Snapshot RouteSnapshot `json:"snapshot"`
}

// Quote is the server's calculation for a direction. Amounts and rate values
// remain decimal strings so their precision does not depend on floating point.
type Quote struct {
	Route        Route             `json:"route"`
	SelectorFees SelectorFees      `json:"selector_fees"`
	Amounts      QuoteAmounts      `json:"amounts"`
	Components   []json.RawMessage `json:"components"`
	Rate         QuoteRate         `json:"rate"`
	BaseRate     *QuoteBaseRate    `json:"base_rate"`
	Adjustments  *QuoteAdjustments `json:"adjustments"`
	Promo        QuotePromo        `json:"promo"`
	TaskPayload  json.RawMessage   `json:"task_payload"`
}

// QuoteAmounts provides the exact give and receive amounts for a calculation.
type QuoteAmounts struct {
	Give    string `json:"give"`
	Receive string `json:"receive"`
}

// QuoteRate describes the rate selected for the specific request.
type QuoteRate struct {
	Display  string          `json:"display"`
	Value    string          `json:"value"`
	Source   string          `json:"source"`
	Selected *string         `json:"selected"`
	Modes    json.RawMessage `json:"modes"`
}

// QuoteBaseRate records the direction rate before city and fee adjustments.
type QuoteBaseRate struct {
	Display   *string         `json:"display"`
	Value     *string         `json:"value"`
	Available *bool           `json:"available"`
	Source    string          `json:"source"`
	Selected  *string         `json:"selected"`
	Modes     json.RawMessage `json:"modes"`
	Note      string          `json:"note"`
}

// QuoteAdjustments records the inputs that affected this calculation.
type QuoteAdjustments struct {
	CityID                   *int64            `json:"city_id"`
	SelectedFeeType          *string           `json:"selected_fee_type"`
	SelectedFees             []SelectedFee     `json:"selected_fees"`
	SelectorFees             []json.RawMessage `json:"selector_fees"`
	CheckboxFees             []json.RawMessage `json:"checkbox_fees"`
	CardVerificationRequired *bool             `json:"card_verification_required"`
}

// QuotePromo reports whether the promotion changed the receive amount.
type QuotePromo struct {
	Applied           bool   `json:"applied"`
	BaseReceiveAmount string `json:"base_receive_amount"`
}

// OrderRequest carries the direction, amounts and fields required by the
// selected operation contract. String amounts retain their decimal precision.
type OrderRequest struct {
	QuoteRequest
	OutcomeAmount   string         `json:"outcome_amount,omitempty"`
	ReceiveAmount   string         `json:"receive_amount,omitempty"`
	IncomeAccount   string         `json:"income_account,omitempty"`
	OutcomeAccount  string         `json:"outcome_account,omitempty"`
	FromRequisite   string         `json:"from_requisite,omitempty"`
	ToRequisite     string         `json:"to_requisite,omitempty"`
	FieldsIn        map[string]any `json:"fields_in,omitempty"`
	FieldsOut       map[string]any `json:"fields_out,omitempty"`
	DirectionFields map[string]any `json:"direction_fields,omitempty"`
	// UserFields accepts dynamic values and arrays of uploaded file tokens.
	UserFields map[string]any     `json:"user_fields,omitempty"`
	ExtraOut   map[string]any     `json:"extra_out,omitempty"`
	Country    *string            `json:"country,omitempty"`
	Handover   *HandoverSelection `json:"handover,omitempty"`
	DeviceType string             `json:"device_type,omitempty"`
	Snapshot   RouteSnapshot      `json:"snapshot,omitempty"`

	// Deprecated: Orders use the email of the API key owner.
	Email string `json:"email,omitempty"`
}

// JSON prepares a bounded wire representation for order recovery. A caller can
// persist these exact bytes with its idempotency key and pass them to CreateRaw
// on any attempt. The default request limit is 4 MiB; use JSONWithLimit only
// when the configured client accepts a larger body.
func (r OrderRequest) JSON() (json.RawMessage, error) {
	return r.JSONWithLimit(httpclient.DefaultMaxRequestBytes)
}

// JSONWithLimit prepares the exact order JSON under an explicit positive byte
// limit. CreateRaw applies the client's own MaxRequestBytes independently, so
// callers using a larger limit must configure both sides consistently.
func (r OrderRequest) JSONWithLimit(maxBytes int64) (json.RawMessage, error) {
	return httpclient.MarshalJSONWithLimit(r, maxBytes)
}

// HandoverSelection identifies an office, courier or previously agreed
// transfer for a supported cash direction.
type HandoverSelection struct {
	Method   string `json:"method"`
	OfficeID int64  `json:"office_id,omitempty"`
	Address  string `json:"address,omitempty"`
}

// PreflightResult wraps the outcome of server-side checking in the API result.
type PreflightResult struct {
	Preflight Preflight `json:"preflight"`
}

// Preflight describes whether the current input can proceed to order creation.
type Preflight struct {
	Allowed           bool                        `json:"allowed"`
	CanCreateOrder    bool                        `json:"can_create_order"`
	MissingFields     []MissingField              `json:"missing_fields"`
	ValidationErrors  ValidationErrors            `json:"validation_errors"`
	ValidationIssues  []ValidationIssue           `json:"validation_issues"`
	Checks            PreflightChecks             `json:"checks"`
	Quote             Quote                       `json:"quote"`
	OperationContract OperationContract           `json:"operation_contract"`
	Requirements      verification.RequirementSet `json:"requirements"`
	Snapshot          RouteSnapshot               `json:"snapshot"`
}

// ValidationErrors maps order field names to localized validation messages.
// Older installations may encode an empty map as an empty array.
type ValidationErrors map[string][]string

// UnmarshalJSON reads the validation map and accepts the historical empty-array form.
func (v *ValidationErrors) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var legacy []json.RawMessage
		if err := json.Unmarshal(trimmed, &legacy); err != nil {
			return err
		}
		if len(legacy) == 0 {
			*v = make(ValidationErrors)
			return nil
		}
	}

	var fields map[string][]string
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return err
	}
	*v = fields
	return nil
}

// MissingField identifies a direction field still required before creation.
type MissingField struct {
	Field   string `json:"field"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

// ValidationIssue carries a stable issue code and its localized explanation.
type ValidationIssue struct {
	Field    *string         `json:"field"`
	Code     string          `json:"code"`
	Message  string          `json:"message"`
	Severity string          `json:"severity"`
	Meta     json.RawMessage `json:"meta"`
}

// PreflightChecks separates local validation from external checks at order creation.
type PreflightChecks struct {
	Local    string `json:"local"`
	External string `json:"external"`
}

// Quote calculates amounts without creating an order or reserving liquidity.
// A success response missing the route, amounts, rate or signed snapshot is a
// protocol error because it cannot safely be used for a subsequent order.
func (c *Client) Quote(ctx context.Context, input QuoteRequest, options ...api.RequestOptions) (api.Response[QuoteResult], error) {
	response, err := httpclient.Do[QuoteResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: exchangePath + "/quotes", Signed: true, Body: input, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	quote := response.Result.Quote
	if quote.Route.ID <= 0 || quote.Amounts.Give == "" || quote.Amounts.Receive == "" ||
		quote.Rate.Value == "" || !validRouteSnapshot(response.Result.Snapshot, quote.Route.ID) {
		return api.Response[QuoteResult]{}, &api.ProtocolError{
			Reason: "invalid quote result", Metadata: response.Metadata,
		}
	}
	return response, nil
}
