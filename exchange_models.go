package exchanger

import (
	"encoding/json"
)

// ExchangeQuoteAmounts preserves the give and receive amounts as decimal strings.
//
// Their units follow the direction of the selected route.
type ExchangeQuoteAmounts struct {
	Give    string `json:"give"`
	Receive string `json:"receive"`
}

// ExchangeQuoteRate describes the effective rate used for this calculation.
//
// Display text can be localized, while the numeric value retains its decimal
// spelling.
type ExchangeQuoteRate struct {
	Display  string                      `json:"display"`
	Value    string                      `json:"value"`
	Source   string                      `json:"source"`
	Selected *string                     `json:"selected"`
	Modes    Dictionary[json.RawMessage] `json:"modes"`
}

// ExchangeQuoteBaseRate describes the underlying rate when it is available.
//
// A route can withhold its base price while still providing a usable final quote.
type ExchangeQuoteBaseRate struct {
	Display   *string                     `json:"display"`
	Value     *string                     `json:"value"`
	Available bool                        `json:"available"`
	Source    string                      `json:"source"`
	Selected  *string                     `json:"selected"`
	Modes     Dictionary[json.RawMessage] `json:"modes"`
	Note      string                      `json:"note"`
}

// UnmarshalJSON applies the base rate's availability rule to every quote,
// including quotes nested in preflight and simulation results. A published
// value is available by default. City-specific pricing can instead return
// an explicit false flag with null display and value fields.
func (rate *ExchangeQuoteBaseRate) UnmarshalJSON(data []byte) error {
	// fields avoids recursion while keeping the declared JSON field names.
	type fields ExchangeQuoteBaseRate
	var wire struct {
		fields
		Available *bool `json:"available"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	wire.fields.Available = wire.Value != nil
	if wire.Available != nil {
		wire.fields.Available = *wire.Available
	}
	*rate = ExchangeQuoteBaseRate(wire.fields)
	return nil
}

// ExchangeSelectedFee identifies a selected charge within its fee scope.
//
// Keep the scope with the ID when a route exposes multiple fee groups.
type ExchangeSelectedFee struct {
	ID    int64  `json:"id"`
	Scope string `json:"scope"`
}

// ExchangeQuoteAdjustments records which city, fees and verification choices
// affected the calculated price.
//
// The server determines the actual adjustment amounts.
type ExchangeQuoteAdjustments struct {
	CityID                   *int64                `json:"city_id"`
	SelectedFeeType          *string               `json:"selected_fee_type"`
	SelectedFees             []ExchangeSelectedFee `json:"selected_fees"`
	SelectorFees             []json.RawMessage     `json:"selector_fees"`
	CheckboxFees             []json.RawMessage     `json:"checkbox_fees"`
	CardVerificationRequired bool                  `json:"card_verification_required"`
}

// ExchangeQuotePromo shows whether a promotion affected the quote.
//
// Compare the base receive amount with the final customer amount to explain the
// adjustment.
type ExchangeQuotePromo struct {
	Applied           bool   `json:"applied"`
	BaseReceiveAmount string `json:"base_receive_amount"`
}

// ExchangeQuote reports the calculated price for one direction and amount.
//
// Use the final amounts for customer confirmation and retain the accompanying
// route snapshot.
type ExchangeQuote struct {
	SelectorFees ExchangeSelectorFees     `json:"selector_fees"`
	Route        ExchangeRoute            `json:"route"`
	Amounts      ExchangeQuoteAmounts     `json:"amounts"`
	Components   []json.RawMessage        `json:"components"`
	Rate         ExchangeQuoteRate        `json:"rate"`
	BaseRate     ExchangeQuoteBaseRate    `json:"base_rate"`
	Adjustments  ExchangeQuoteAdjustments `json:"adjustments"`
	Promo        ExchangeQuotePromo       `json:"promo"`
	TaskPayload  json.RawMessage          `json:"task_payload"`
}

// QuoteResult binds a calculated quote to the route snapshot used to produce it.
//
// Carry that snapshot forward with the same pricing inputs when preparing an
// order.
type QuoteResult struct {
	Quote    ExchangeQuote `json:"quote"`
	Snapshot RouteSnapshot `json:"snapshot"`
}

// PreflightChecks separates local order checks from external verification.
//
// A deferred external check may still affect the outcome after submission.
type PreflightChecks struct {
	Local    string `json:"local"`
	External string `json:"external"`
}

// APIIssue describes a single validation or business rule failure.
//
// Use the stable code for application logic and the field path to locate the
// affected control.
type APIIssue struct {
	Field    *string         `json:"field"`
	Code     string          `json:"code"`
	Message  string          `json:"message"`
	Severity string          `json:"severity"`
	Meta     json.RawMessage `json:"meta"`
}

// MissingField locates an unanswered required input in a preflight result.
//
// Use its type and message to guide the next form step.
type MissingField struct {
	Field   string `json:"field"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

// ExchangeOrderPreflight reports whether an order can be submitted with the
// current input.
//
// Inspect missing fields, validation issues and deferred checks before asking for
// approval.
type ExchangeOrderPreflight struct {
	Checks            PreflightChecks          `json:"checks"`
	ValidationIssues  []APIIssue               `json:"validation_issues"`
	Allowed           bool                     `json:"allowed"`
	CanCreateOrder    bool                     `json:"can_create_order"`
	MissingFields     []MissingField           `json:"missing_fields"`
	ValidationErrors  Dictionary[[]string]     `json:"validation_errors"`
	Quote             ExchangeQuote            `json:"quote"`
	OperationContract OperationContract        `json:"operation_contract"`
	Requirements      VerificationRequirements `json:"requirements"`
	Snapshot          RouteSnapshot            `json:"snapshot"`
}

// Simulation reports the outcome of a sandbox rehearsal.
//
// Use the preflight details to test a checkout flow without submitting an actual
// exchange.
type Simulation struct {
	ID              string                 `json:"id"`
	WillCreateOrder bool                   `json:"will_create_order"`
	CreatedTaskID   *int64                 `json:"created_task_id"`
	Preflight       ExchangeOrderPreflight `json:"preflight"`
	EventID         string                 `json:"event_id"`
}

// SimulationResult returns a sandbox rehearsal along with its preflight outcome.
//
// Inspect the simulation record before comparing it with the intended checkout.
type SimulationResult struct {
	Simulation Simulation `json:"simulation"`
}

// PreflightResult contains the proposed order's readiness assessment.
//
// An HTTP success can still carry a list of missing fields that blocks submission.
type PreflightResult struct {
	Preflight ExchangeOrderPreflight `json:"preflight"`
}

// OrderReceipt contains the order returned by a successful mutation.
//
// Keep its public identifier and the request metadata for later reconciliation.
type OrderReceipt struct {
	confidential
	Order Order `json:"order"`
}
