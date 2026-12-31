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

// maxSelectedFees matches the number of choices the pricing engine can apply
// to one calculation. Reject larger lists instead of quoting a partial set.
const maxSelectedFees = 128

// FeeChoice selects an option advertised by the route. Scope disambiguates
// fee identifiers when a route exposes multiple selection groups. Use
// "common" or "individual" when the option specifies a scope.
type FeeChoice struct {
	ID    int64  `json:"id"`
	Scope string `json:"scope,omitempty"`
}

// QuoteInput identifies the exchange and the amount the customer gives.
// Use a route identifier alone or select each side of a currency pair by
// one ID or one code. Amount is a positive plain decimal string. Exponent
// notation and locale-specific separators are invalid.
//
// Leave TypeRate empty to use the route default. For a selectable rate,
// set it to "fixed" or "floating" and keep that choice through submission.
// Include up to 128 fee choices. The SDK never trims a larger list.
type QuoteInput struct {
	confidential
	RouteID                  int64           `json:"route_id,omitempty"`
	FromCurrencyID           int64           `json:"from_currency_id,omitempty"`
	ToCurrencyID             int64           `json:"to_currency_id,omitempty"`
	From                     string          `json:"from,omitempty"`
	To                       string          `json:"to,omitempty"`
	Amount                   string          `json:"amount"`
	CityID                   int64           `json:"city_id,omitempty"`
	TypeRate                 string          `json:"type_rate,omitempty"`
	SelectedFees             []FeeChoice     `json:"selected_fees,omitempty"`
	CheckboxAgreements       map[string]bool `json:"checkbox_agreements,omitempty"`
	CardVerificationRequired *bool           `json:"card_verification_required,omitempty"`
	PromoCode                string          `json:"promo_code,omitempty"`
}

// Handover selects the cash delivery method offered by a city. Supply
// OfficeID for pickup at an office or a nonblank Address of at most 1,000
// characters for courier delivery. The agreement method accepts neither.
type Handover struct {
	confidential
	Method   string `json:"method"`
	OfficeID int64  `json:"office_id,omitempty"`
	Address  string `json:"address,omitempty"`
}

// valid checks the exact combination of fields for the selected cash method.
// Count Unicode code points so a multibyte street name has the same limit as
// an ASCII address. A pickup request must never include a courier address.
func (choice Handover) valid() bool {
	switch choice.Method {
	case "office":
		return choice.OfficeID > 0 && choice.Address == ""
	case "courier":
		return choice.OfficeID == 0 && present(choice.Address) && utf8.RuneCountInString(choice.Address) <= 1000
	case "agreement":
		return choice.OfficeID == 0 && choice.Address == ""
	default:
		return false
	}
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

// orderField accepts only the exact JSON names of OrderInput and its embedded
// QuoteInput. The standard struct decoder alone would silently skip unknown
// fields and match differently cased keys, while the server sees the raw bytes.
func orderField(name string) bool {
	switch name {
	case "route_id", "from_currency_id", "to_currency_id", "from", "to",
		"amount", "city_id", "type_rate", "selected_fees", "checkbox_agreements",
		"card_verification_required", "promo_code",
		"country", "handover", "outcome_amount", "income_account", "outcome_account",
		"fields_in", "fields_out", "direction_fields", "user_fields", "extra_out",
		"device_type", "snapshot":
		return true
	default:
		return false
	}
}

// verifyOrderReplay inspects the saved document without changing any bytes.
// A pointer distinguishes an omitted or null rate from an empty string.
// Only the former leaves the rate choice to the server.
func verifyOrderReplay(body json.RawMessage, maxBytes int64) error {
	supplied := make(map[string]bool)
	if err := validateJSONFields(body, maxBytes, func(name string) bool {
		supplied[name] = true
		return orderField(name)
	}); err != nil {
		return err
	}
	var saved struct {
		OrderInput
		Rate       *string                      `json:"type_rate"`
		City       *int64                       `json:"city_id"`
		Country    *string                      `json:"country"`
		Agreements map[string]*bool             `json:"checkbox_agreements"`
		Outcome    *string                      `json:"outcome_amount"`
		Fees       []map[string]json.RawMessage `json:"selected_fees"`
		Cash       map[string]json.RawMessage   `json:"handover"`
	}
	if err := json.Unmarshal(body, &saved); err != nil {
		return validationError("invalid saved order")
	}
	// An explicitly null or zero selector is still present in the saved
	// request. Only a missing key can be treated as a Go zero-value default.
	if (supplied["route_id"] && saved.RouteID <= 0) ||
		(supplied["from_currency_id"] && saved.FromCurrencyID <= 0) ||
		(supplied["to_currency_id"] && saved.ToCurrencyID <= 0) ||
		(supplied["from"] && !present(saved.From)) || (supplied["to"] && !present(saved.To)) {
		return validationError("invalid saved route selector")
	}
	// Decoding null into a plain bool or int silently produces a zero value.
	// Keep the wire distinction until each optional choice has been checked.
	if saved.City != nil && *saved.City <= 0 {
		return validationError("invalid saved city identifier")
	}
	if saved.Country != nil && !countryPattern.MatchString(*saved.Country) {
		return validationError("invalid saved country code")
	}
	if supplied["checkbox_agreements"] && saved.Agreements == nil {
		return validationError("checkbox agreements must be an object")
	}
	for _, agreed := range saved.Agreements {
		if agreed == nil {
			return validationError("each checkbox answer must be a boolean")
		}
	}
	if supplied["selected_fees"] && saved.Fees == nil {
		return validationError("selected fees must be an array")
	}
	for _, fields := range saved.Fees {
		var fee FeeChoice
		if json.Unmarshal(fields["id"], &fee.ID) != nil {
			return validationError("invalid saved fee identifier")
		}
		if scope, ok := fields["scope"]; ok {
			if len(fields) != 2 || json.Unmarshal(scope, &fee.Scope) != nil || fee.Scope == "" {
				return validationError("invalid saved fee selection")
			}
		} else if len(fields) != 1 {
			return validationError("unexpected saved fee field")
		}
		saved.SelectedFees = append(saved.SelectedFees, fee)
	}
	// Both fields may be null. A supplied string must carry an actual
	// amount and an object must identify a specific handover method.
	if saved.Outcome != nil {
		if *saved.Outcome == "" {
			return validationError("invalid saved outcome amount")
		}
		saved.OutcomeAmount = *saved.Outcome
	}
	if saved.Cash != nil {
		choice, err := savedHandover(saved.Cash)
		if err != nil {
			return err
		}
		saved.Handover = choice
	}
	if saved.Rate != nil {
		if *saved.Rate == "" {
			return validationError("invalid saved rate mode")
		}
		saved.TypeRate = *saved.Rate
	}
	return saved.OrderInput.validate()
}

// savedHandover accepts only the selected method's exact field names.
// Counting keys rejects unrelated data even when its value is null or empty.
// OrderInput validates the decoded office number or address before dispatch.
func savedHandover(fields map[string]json.RawMessage) (*Handover, error) {
	var choice Handover
	if json.Unmarshal(fields["method"], &choice.Method) != nil {
		return nil, validationError("missing saved handover method")
	}
	switch choice.Method {
	case "office":
		if len(fields) != 2 || json.Unmarshal(fields["office_id"], &choice.OfficeID) != nil {
			return nil, validationError("office handover requires only an office ID")
		}
	case "courier":
		if len(fields) != 2 || json.Unmarshal(fields["address"], &choice.Address) != nil {
			return nil, validationError("courier handover requires only an address")
		}
	case "agreement":
		if len(fields) != 1 {
			return nil, validationError("agreement handover accepts only its method")
		}
	default:
		return nil, validationError("invalid saved handover method")
	}
	return &choice, nil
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

// countryPattern limits a country selection to the two ASCII letters
// accepted by checkout, while a missing choice uses the route's own defaults.
var countryPattern = regexp.MustCompile(`^[A-Za-z]{2}$`)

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

// completePair accepts an explicit route alone or one selector per currency.
// The source and destination may use different kinds of selector.
func completePair(route, fromID, toID int64, from, to string) bool {
	if utf8.RuneCountInString(from) > 64 || utf8.RuneCountInString(to) > 64 {
		return false
	}
	if min(route, fromID, toID) < 0 || (from != "" && !present(from)) || (to != "" && !present(to)) {
		return false
	}
	if route > 0 {
		return fromID == 0 && toID == 0 && from == "" && to == ""
	}
	return (fromID > 0) != (from != "") && (toID > 0) != (to != "")
}

// validate ensures that a quote specifies both a route and an exact amount.
// It never normalizes or guesses values supplied by the caller.
func (input QuoteInput) validate() error {
	if !positiveDecimal(input.Amount) {
		return validationError("amount must be a positive decimal string")
	}
	if input.CityID < 0 {
		return validationError("the city identifier cannot be negative")
	}
	if !completePair(input.RouteID, input.FromCurrencyID, input.ToCurrencyID, input.From, input.To) {
		return validationError("select a route or both exchange currencies")
	}
	if input.TypeRate != "" && !rateMode(input.TypeRate) {
		return validationError("rate mode must be fixed or floating")
	}
	if utf8.RuneCountInString(input.PromoCode) > 64 {
		return validationError("promo code exceeds 64 characters")
	}
	if len(input.SelectedFees) > maxSelectedFees {
		return validationError("select at most 128 fees")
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
	if input.Country != "" && !countryPattern.MatchString(input.Country) {
		return validationError("country must contain two ASCII letters")
	}
	if utf8.RuneCountInString(input.IncomeAccount) > 255 || utf8.RuneCountInString(input.OutcomeAccount) > 255 {
		return validationError("exchange accounts must fit within 255 characters each")
	}
	if utf8.RuneCountInString(input.DeviceType) > 32 {
		return validationError("device type exceeds 32 characters")
	}
	if input.OutcomeAmount != "" && !positiveDecimal(input.OutcomeAmount) {
		return validationError("invalid outcome amount")
	}
	if input.Handover != nil && !input.Handover.valid() {
		return validationError("invalid cash handover selection")
	}
	if input.Snapshot != nil {
		var original RouteSnapshot
		if json.Unmarshal(input.Snapshot.raw, &original) != nil ||
			(input.RouteID != 0 && original.RouteID != input.RouteID) {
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
