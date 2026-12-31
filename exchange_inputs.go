package exchanger

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Fields stores caller-provided JSON values under installation-defined keys.
// Use json.Marshal on individual strings or token slices to retain their JSON
// type. Numbers should be encoded from exact decimal strings.
type Fields map[string]json.RawMessage

// FeeChoice selects an option advertised by the route. Scope disambiguates
// fee identifiers when a route exposes multiple selection groups. Use
// "common" or "individual" when the option specifies a scope.
type FeeChoice struct {
	ID    int64  `json:"id"`
	Scope string `json:"scope,omitempty"`
}

// QuoteInput identifies the exchange and the amount the customer gives.
// Use a route identifier or both sides of a pair. Amount is a positive plain
// decimal string. Exponent notation and locale-specific separators are invalid.
type QuoteInput struct {
	confidential
	RouteID                  int64           `json:"route_id,omitempty"`
	DirectionID              int64           `json:"direction_id,omitempty"`
	IncomePaymentSystem      int64           `json:"income_payment_system,omitempty"`
	OutcomePaymentSystem     int64           `json:"outcome_payment_system,omitempty"`
	FromCurrencyID           int64           `json:"from_currency_id,omitempty"`
	ToCurrencyID             int64           `json:"to_currency_id,omitempty"`
	From                     string          `json:"from,omitempty"`
	To                       string          `json:"to,omitempty"`
	FromCode                 string          `json:"from_code,omitempty"`
	ToCode                   string          `json:"to_code,omitempty"`
	Amount                   string          `json:"amount"`
	CityID                   int64           `json:"city_id,omitempty"`
	TypeRate                 string          `json:"type_rate,omitempty"`
	SelectedFees             []FeeChoice     `json:"selected_fees,omitempty"`
	CheckboxAgreements       map[string]bool `json:"checkbox_agreements,omitempty"`
	CardVerificationRequired *bool           `json:"card_verification_required,omitempty"`
	PromoCode                string          `json:"promo_code,omitempty"`
}

// Handover selects the cash delivery method offered by a city. Supply
// OfficeID for pickup at an office or Address for courier delivery.
type Handover struct {
	confidential
	Method   string `json:"method"`
	OfficeID int64  `json:"office_id,omitempty"`
	Address  string `json:"address,omitempty"`
}

// OrderInput extends the quoted price with payment details and dynamic
// fields. Use the same value for simulation, preflight and submission unless
// the server asks for corrections. Preserve the returned snapshot unchanged.
type OrderInput struct {
	QuoteInput
	Country         string         `json:"country,omitempty"`
	Handover        *Handover      `json:"handover,omitempty"`
	OutcomeAmount   string         `json:"outcome_amount,omitempty"`
	IncomeAccount   string         `json:"income_account,omitempty"`
	OutcomeAccount  string         `json:"outcome_account,omitempty"`
	FieldsIn        Fields         `json:"fields_in,omitempty"`
	FieldsOut       Fields         `json:"fields_out,omitempty"`
	DirectionFields Fields         `json:"direction_fields,omitempty"`
	UserFields      Fields         `json:"user_fields,omitempty"`
	ExtraOut        Fields         `json:"extra_out,omitempty"`
	DeviceType      string         `json:"device_type,omitempty"`
	Snapshot        *RouteSnapshot `json:"snapshot,omitempty"`
}

// PayoutInput requests a withdrawal to a supported destination. Express Amount
// in the base balance currency using the precision in PayoutOptions.Balance.
// A nil Amount means the entire available balance. An empty amount is invalid.
type PayoutInput struct {
	confidential
	CurrencyID int64   `json:"currency_id"`
	Wallet     string  `json:"wallet"`
	Amount     *string `json:"amount,omitempty"`
}

// requestInput gives each write a local validation step before signing.
// The server remains authoritative for dynamic fields and eligibility.
type requestInput interface {
	validate() error
}

// encodeInput produces a bounded JSON object for transport or durable storage.
// Preserve snapshot bytes verbatim, including whitespace and HTML characters
// that the standard JSON encoder would normalize inside a nested marshaler.
func encodeInput(input requestInput, maxBytes int64) (json.RawMessage, error) {
	if err := checkInputSize(input, maxBytes); err != nil {
		return nil, err
	}
	if err := input.validate(); err != nil {
		return nil, err
	}
	var snapshot []byte
	if order, ok := input.(OrderInput); ok && order.Snapshot != nil {
		snapshot = order.Snapshot.raw
		order.Snapshot = nil
		input = order
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, validationError("cannot encode the supplied JSON fields")
	}
	if snapshot != nil {
		body = append(body[:len(body)-1], `,"snapshot":`...)
		body = append(body, snapshot...)
		body = append(body, '}')
	}
	if err := validateJSON(body, maxBytes); err != nil {
		return nil, err
	}
	return body, nil
}

// verifyOrderReplay inspects the saved document without changing any bytes.
// Another SDK may have written a numeric rate selector. Read it separately
// so the same validation applies to its string and integer representations.
func verifyOrderReplay(body json.RawMessage, maxBytes int64) error {
	if err := validateJSON(body, maxBytes); err != nil {
		return err
	}
	var saved struct {
		OrderInput
		Rate json.RawMessage `json:"type_rate"`
	}
	if err := json.Unmarshal(body, &saved); err != nil {
		return validationError("invalid saved order")
	}
	switch string(saved.Rate) {
	case "", "null":
		// An omitted or null selector leaves the route default in effect.
	case "0", "1":
		saved.TypeRate = string(saved.Rate)
	default:
		if json.Unmarshal(saved.Rate, &saved.TypeRate) != nil || saved.TypeRate == "" {
			return validationError("invalid saved rate mode")
		}
	}
	return saved.OrderInput.validate()
}

// verifyPayoutReplay checks the saved document and returns the currency ID
// for receipt validation without decoding or serializing the payload again.
// An unknown spelling of amount could otherwise trigger a full withdrawal.
// An explicit null and an omitted amount are both valid full-balance requests.
func verifyPayoutReplay(body json.RawMessage, maxBytes int64) (int64, error) {
	if err := validateJSON(body, maxBytes); err != nil {
		return 0, err
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields["currency_id"] == nil || fields["wallet"] == nil {
		return 0, validationError("saved payout must contain currency_id and wallet")
	}
	for name := range fields {
		switch name {
		case "currency_id", "wallet", "amount":
		default:
			return 0, validationError("saved payout accepts only currency_id, wallet and amount")
		}
	}
	var input PayoutInput
	if err := json.Unmarshal(body, &input); err != nil {
		return 0, validationError("invalid saved payout")
	}
	if err := input.validate(); err != nil {
		return 0, err
	}
	return input.CurrencyID, nil
}

var decimalPattern = regexp.MustCompile(`^[0-9]+([.][0-9]+)?$`)
var withdrawalPattern = regexp.MustCompile(`^[0-9]{1,30}([.][0-9]{1,18})?$`)

// positiveDecimal validates the original spelling of a monetary amount
// without converting it to a binary number or stripping significant zeros.
func positiveDecimal(value string) bool {
	return decimalPattern.MatchString(value) && strings.ContainsAny(value, "123456789")
}

// present checks user-visible strings for substantive content while leaving
// the original spelling intact for signing and transmission.
func present(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}

// completePair accepts a route or both sides of a currency pair. Mixing a
// numeric identifier and a code is allowed when each side can be resolved.
func completePair(route, direction, fromID, toID int64, from, to string) bool {
	if min(route, direction, fromID, toID) < 0 || (route != 0 && direction != 0 && route != direction) {
		return false
	}
	return route > 0 || direction > 0 || ((fromID > 0 || present(from)) && (toID > 0 || present(to)))
}

// validate ensures that a quote specifies both a route and an exact amount.
// It never normalizes or guesses values supplied by the caller.
func (input QuoteInput) validate() error {
	if !positiveDecimal(input.Amount) {
		return validationError("amount must be a positive decimal string")
	}
	if min(input.RouteID, input.DirectionID, input.CityID) < 0 ||
		min(input.IncomePaymentSystem, input.OutcomePaymentSystem, input.FromCurrencyID, input.ToCurrencyID) < 0 {
		return validationError("exchange identifiers cannot be negative")
	}
	if input.RouteID != 0 && input.DirectionID != 0 && input.RouteID != input.DirectionID {
		return validationError("route_id and direction_id must match")
	}
	source := input.IncomePaymentSystem > 0 || input.FromCurrencyID > 0 || present(input.From) || present(input.FromCode)
	destination := input.OutcomePaymentSystem > 0 || input.ToCurrencyID > 0 || present(input.To) || present(input.ToCode)
	if input.RouteID == 0 && input.DirectionID == 0 && !(source && destination) {
		return validationError("select a route or both exchange currencies")
	}
	switch input.TypeRate {
	case "", "fixed", "floating", "0", "1":
	default:
		return validationError("rate mode must be fixed, floating, 0 or 1")
	}
	for _, fee := range input.SelectedFees {
		if fee.ID <= 0 {
			return validationError("selected fees require positive identifiers")
		}
		if fee.Scope != "" && fee.Scope != "common" && fee.Scope != "individual" {
			return validationError("selected fee scope must be common or individual")
		}
	}
	return nil
}

// validate checks the pricing fields, optional output amount and original
// signed route identity before preparing a new exchange order.
func (input OrderInput) validate() error {
	if err := input.QuoteInput.validate(); err != nil {
		return err
	}
	if input.OutcomeAmount != "" && !positiveDecimal(input.OutcomeAmount) {
		return validationError("invalid outcome amount")
	}
	if input.Snapshot != nil {
		var original RouteSnapshot
		if json.Unmarshal(input.Snapshot.raw, &original) != nil ||
			(input.RouteID != 0 && original.RouteID != input.RouteID) ||
			(input.DirectionID != 0 && original.RouteID != input.DirectionID) {
			return validationError("the snapshot does not match this exchange")
		}
	}
	return nil
}

// validate distinguishes a deliberately omitted payout amount from a
// malformed or zero amount that could otherwise trigger a full withdrawal.
func (input PayoutInput) validate() error {
	walletLength := utf8.RuneCountInString(input.Wallet)
	if input.CurrencyID <= 0 || !present(input.Wallet) || walletLength < 2 || walletLength > 191 {
		return validationError("a payout currency and wallet are required")
	}
	if input.Amount != nil && (!withdrawalPattern.MatchString(*input.Amount) || !positiveDecimal(*input.Amount)) {
		return validationError("invalid payout amount")
	}
	return nil
}

// JSON prepares the original order document for storage with its idempotency
// key. Pass those same bytes to Exchange.SubmitJSON on every attempt.
func (input OrderInput) JSON() (json.RawMessage, error) {
	return input.JSONWithLimit(DefaultMaxRequestBytes)
}

// JSONWithLimit applies the installation's byte budget when preparing an
// order for recovery. The maximum includes dynamic fields and the snapshot.
func (input OrderInput) JSONWithLimit(maxBytes int64) (json.RawMessage, error) {
	return encodeInput(input, maxBytes)
}

// JSON prepares a validated payout document for durable storage. Pass the
// bytes and their original key to Payouts.RequestJSON on each attempt.
func (input PayoutInput) JSON() (json.RawMessage, error) {
	return input.JSONWithLimit(DefaultMaxRequestBytes)
}

// JSONWithLimit checks the full serialized withdrawal against a custom
// request budget before any network operation can run.
func (input PayoutInput) JSONWithLimit(maxBytes int64) (json.RawMessage, error) {
	return encodeInput(input, maxBytes)
}
