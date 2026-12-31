package exchanger

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
)

// PaymentSystemQuery filters the payment system catalog by side, network or
// payment and currency identifiers. Set Side to give, receive or both. Leave
// Sort empty to preserve installation order.
type PaymentSystemQuery struct {
	Window
	Sort           string
	ID             int64
	PaymentID      int64
	CodeCurrencyID int64
	Side           string
	FromCurrencyID int64
	ToCurrencyID   int64
	CurrencyCode   string
	LetterCode     string
	ShortCode      string
	Network        string
}

// values maps payment and currency filters into their separate API namespaces.
// Invalid pagination and negative identifiers fail before signing.
func (query PaymentSystemQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	setText(values, "sort", query.Sort)
	if err := setNumber(values, "filter[id]", query.ID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[payment_id]", query.PaymentID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[code_currency_id]", query.CodeCurrencyID); err != nil {
		return nil, err
	}
	setText(values, "filter[side]", query.Side)
	if err := setNumber(values, "filter[from_currency_id]", query.FromCurrencyID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[to_currency_id]", query.ToCurrencyID); err != nil {
		return nil, err
	}
	setText(values, "filter[currency_code]", query.CurrencyCode)
	setText(values, "filter[letter_code]", query.LetterCode)
	setText(values, "filter[short_code]", query.ShortCode)
	setText(values, "filter[network]", query.Network)
	return values, nil
}

// RouteQuery filters active directions by route ID or currency pair. From and
// To are codes. The numeric currency filters identify a particular payment
// system when several share a code.
type RouteQuery struct {
	Window
	Sort           string
	ID             int64
	FromCurrencyID int64
	ToCurrencyID   int64
	From           string
	To             string
}

// values encodes both currency sides independently and preserves the requested
// sort expression. Negative identifiers and incompatible window settings are
// rejected locally.
func (query RouteQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	setText(values, "sort", query.Sort)
	if err := setNumber(values, "filter[id]", query.ID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[from_currency_id]", query.FromCurrencyID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[to_currency_id]", query.ToCurrencyID); err != nil {
		return nil, err
	}
	setText(values, "filter[from]", query.From)
	setText(values, "filter[to]", query.To)
	return values, nil
}

// Selector identifies a route for [Catalog.Resolve] and [Catalog.Capabilities].
// Supply RouteID alone or identify both currencies in the direction of the
// exchange. Use either an ID or a code for each side of the pair.
type Selector struct {
	nonBody
	RouteID        int64
	FromCurrencyID int64
	ToCurrencyID   int64
	From           string
	To             string
}

// values prepares the unprefixed route lookup parameters. Supplying any
// currency selector alongside an explicit route fails before transmission.
func (query Selector) values() (url.Values, error) {
	values := make(url.Values)
	if !completePair(query.RouteID, query.FromCurrencyID, query.ToCurrencyID, query.From, query.To) {
		return nil, validationError("select a route or both exchange currencies")
	}
	if err := setNumber(values, "route_id", query.RouteID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "from_currency_id", query.FromCurrencyID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "to_currency_id", query.ToCurrencyID); err != nil {
		return nil, err
	}
	setText(values, "from", query.From)
	setText(values, "to", query.To)
	return values, nil
}

// OrderQuery limits the authenticated order history. Choose StatusID or one or
// more status keys, never both. AmountMin and AmountMax remain decimal strings
// throughout query encoding.
type OrderQuery struct {
	Window
	Sort          string
	Status        []string
	StatusID      int64
	ID            int64
	PublicID      string
	TrackingID    string
	Email         string
	FromRequisite string
	ToRequisite   string
	CreatedFrom   string
	CreatedTo     string
	Currency      string
	AmountMin     string
	AmountMax     string
}

// values preserves the ordering of multiple status keys for indexed query
// encoding. Ambiguous status filters and invalid page controls return a
// validation error.
func (query OrderQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	if query.StatusID != 0 && len(query.Status) != 0 {
		return nil, validationError("status and status_id cannot be combined")
	}
	setText(values, "sort", query.Sort)
	for _, value := range query.Status {
		values.Add("filter[status]", value)
	}
	if err := setNumber(values, "filter[status_id]", query.StatusID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[id]", query.ID); err != nil {
		return nil, err
	}
	setText(values, "filter[public_id]", query.PublicID)
	setText(values, "filter[tracking_id]", query.TrackingID)
	setText(values, "filter[email]", query.Email)
	setText(values, "filter[from_requisite]", query.FromRequisite)
	setText(values, "filter[to_requisite]", query.ToRequisite)
	setText(values, "filter[created_from]", query.CreatedFrom)
	setText(values, "filter[created_to]", query.CreatedTo)
	setText(values, "filter[currency]", query.Currency)
	setText(values, "filter[amount_min]", query.AmountMin)
	setText(values, "filter[amount_max]", query.AmountMax)
	return values, nil
}

// ReceiptQuery selects receipts after a server-issued identifier. Pass the
// previous NextAfterID to continue. A zero Limit uses the server default and
// the maximum is 100.
type ReceiptQuery struct {
	nonBody
	AfterID int64
	Limit   int64
}

// values encodes receipt continuation separately from numbered and cursor
// pagination. Negative identifiers and out-of-range limits fail locally.
func (query ReceiptQuery) values() (url.Values, error) {
	values := make(url.Values)
	if query.Limit > 100 {
		return nil, validationError("receipt limit exceeds 100")
	}
	if err := setNumber(values, "after_id", query.AfterID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "limit", query.Limit); err != nil {
		return nil, err
	}
	return values, nil
}

// accepts checks the after-ID contract before a receipt page reaches a caller.
// IDs may have gaps but must increase, and a continuation must name the last
// visible receipt. Null ends the scan, including an empty final batch.
func (query ReceiptQuery) accepts(batch ExchangeOrderReceipts) bool {
	if query.Limit != 0 && int64(len(batch.Receipts)) > query.Limit {
		return false
	}
	last := query.AfterID
	for _, receipt := range batch.Receipts {
		if receipt.ID <= last {
			return false
		}
		last = receipt.ID
	}
	return batch.NextAfterID == nil || (len(batch.Receipts) != 0 && *batch.NextAfterID == last)
}

// VerificationQuery locates requirements for a specific order, a route or the
// two payment systems involved in a proposed exchange. Leave unrelated
// selectors at zero values.
type VerificationQuery struct {
	nonBody
	Order                string
	RouteID              int64
	IncomePaymentSystem  int64
	OutcomePaymentSystem int64
}

// values rejects competing selectors before serializing any private order
// reference. A payment system identifies a route only together with its
// opposite side, so a lone system is invalid even alongside a route ID.
func (query VerificationQuery) values() (url.Values, error) {
	hasPaymentSystem := query.IncomePaymentSystem != 0 || query.OutcomePaymentSystem != 0
	if query.Order != "" && query.RouteID != 0 || hasPaymentSystem && (query.Order != "" || query.RouteID != 0) {
		return nil, validationError("use exactly one verification selector")
	}
	if query.Order != "" {
		order := strings.TrimSpace(query.Order)
		if order == "" || order == "0" || !utf8.ValidString(query.Order) || utf8.RuneCountInString(query.Order) > 128 {
			return nil, validationError("invalid order reference for verification")
		}
	} else if query.RouteID == 0 && (query.IncomePaymentSystem == 0 || query.OutcomePaymentSystem == 0) {
		return nil, validationError("provide an order, a route or both payment systems")
	}

	values := make(url.Values)
	setText(values, "order", query.Order)
	if err := setNumber(values, "route_id", query.RouteID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "income_payment_system", query.IncomePaymentSystem); err != nil {
		return nil, err
	}
	if err := setNumber(values, "outcome_payment_system", query.OutcomePaymentSystem); err != nil {
		return nil, err
	}
	return values, nil
}

// ReviewQuery selects published reviews for a date range, rating or order. A
// nil Rating omits this filter. An explicit rating must be between one and
// five.
type ReviewQuery struct {
	Window
	Rating      *int64
	OrderID     int64
	CreatedFrom string
	CreatedTo   string
}

// values preserves the difference between omitted and invalid ratings. The
// resulting URL parameters contain only explicitly selected filters and page
// controls.
func (query ReviewQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	if query.Rating != nil && (*query.Rating < 1 || *query.Rating > 5) {
		return nil, validationError("rating must be between one and five")
	}
	if query.Rating != nil {
		values.Set("filter[rating]", strconv.FormatInt(*query.Rating, 10))
	}
	if err := setNumber(values, "filter[order_id]", query.OrderID); err != nil {
		return nil, err
	}
	setText(values, "filter[created_from]", query.CreatedFrom)
	setText(values, "filter[created_to]", query.CreatedTo)
	return values, nil
}

// ReferralQuery narrows the referral list by referral ID, referred client or
// signup date. The client identifier and referral identifier address separate
// records.
type ReferralQuery struct {
	Window
	ID          int64
	ClientID    int64
	ClientEmail string
	ClientName  string
	CreatedFrom string
	CreatedTo   string
}

// values maps referral filters to their bracketed query names. It returns an
// error for invalid page controls or a negative identifier.
func (query ReferralQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[id]", query.ID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[client_id]", query.ClientID); err != nil {
		return nil, err
	}
	setText(values, "filter[client_email]", query.ClientEmail)
	setText(values, "filter[client_name]", query.ClientName)
	setText(values, "filter[created_from]", query.CreatedFrom)
	setText(values, "filter[created_to]", query.CreatedTo)
	return values, nil
}

// PartnerExchangeQuery selects referral-linked exchanges by order, referred
// client, settlement state or date. Bonus limits use exact decimal strings in
// the reported currency.
type PartnerExchangeQuery struct {
	Window
	ID              int64
	OrderID         int64
	ClientID        int64
	Status          string
	OrderPublicID   string
	OrderTrackingID string
	ClientEmail     string
	BonusMin        string
	BonusMax        string
	CreatedFrom     string
	CreatedTo       string
}

// values keeps tracking, public and internal order identifiers separate. It
// validates page controls and numeric identifiers before adding the selected
// filters.
func (query PartnerExchangeQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[id]", query.ID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[order_id]", query.OrderID); err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[client_id]", query.ClientID); err != nil {
		return nil, err
	}
	setText(values, "filter[status]", query.Status)
	setText(values, "filter[order_public_id]", query.OrderPublicID)
	setText(values, "filter[order_tracking_id]", query.OrderTrackingID)
	setText(values, "filter[client_email]", query.ClientEmail)
	setText(values, "filter[bonus_min]", query.BonusMin)
	setText(values, "filter[bonus_max]", query.BonusMax)
	setText(values, "filter[created_from]", query.CreatedFrom)
	setText(values, "filter[created_to]", query.CreatedTo)
	return values, nil
}

// PayoutQuery selects previous partner withdrawals. Wallet, currency and status
// are independent filters. Amount bounds are sent as supplied so their decimal
// scale survives signing.
type PayoutQuery struct {
	Window
	ID          int64
	PublicID    string
	Wallet      string
	Status      string
	Currency    string
	AmountMin   string
	AmountMax   string
	CreatedFrom string
	CreatedTo   string
}

// values combines the requested window with nonempty payout filters. It rejects
// negative withdrawal identifiers and inconsistent pagination.
func (query PayoutQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	if err := setNumber(values, "filter[id]", query.ID); err != nil {
		return nil, err
	}
	setText(values, "filter[public_id]", query.PublicID)
	setText(values, "filter[wallet]", query.Wallet)
	setText(values, "filter[status]", query.Status)
	setText(values, "filter[currency]", query.Currency)
	setText(values, "filter[amount_min]", query.AmountMin)
	setText(values, "filter[amount_max]", query.AmountMax)
	setText(values, "filter[created_from]", query.CreatedFrom)
	setText(values, "filter[created_to]", query.CreatedTo)
	return values, nil
}

// EventQuery filters webhook events by type, source resource, status or
// correlation identifier. Use the resource ID as issued, including any leading
// zeros.
type EventQuery struct {
	Window
	Status        string
	EventType     string
	ResourceType  string
	ResourceID    string
	CorrelationID string
	CreatedFrom   string
	CreatedTo     string
}

// values preserves opaque event and resource identifiers without numeric
// conversion. Invalid pagination is rejected before encoding the filters.
func (query EventQuery) values() (url.Values, error) {
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	setText(values, "filter[status]", query.Status)
	setText(values, "filter[event_type]", query.EventType)
	setText(values, "filter[resource_type]", query.ResourceType)
	setText(values, "filter[resource_id]", query.ResourceID)
	setText(values, "filter[correlation_id]", query.CorrelationID)
	setText(values, "filter[created_from]", query.CreatedFrom)
	setText(values, "filter[created_to]", query.CreatedTo)
	return values, nil
}

// DeliveryQuery selects webhook delivery attempts by receiver, event, delivery
// status or time range. Set EndpointID and EventID to UUIDs, leaving each
// unused filter empty. Use CorrelationID to trace the original API operation.
type DeliveryQuery struct {
	Window
	Status        string
	EndpointID    string
	EventID       string
	EventType     string
	CorrelationID string
	CreatedFrom   string
	CreatedTo     string
}

// values keeps delivery filters independent from request correlation headers.
// Invalid window settings stop the request before any attempt reaches the
// server.
func (query DeliveryQuery) values() (url.Values, error) {
	if (query.EndpointID != "" && !jsoncheck.UUID(query.EndpointID)) ||
		(query.EventID != "" && !jsoncheck.UUID(query.EventID)) {
		return nil, validationError("delivery filters require endpoint and event UUIDs")
	}
	values, err := query.Window.values()
	if err != nil {
		return nil, err
	}
	setText(values, "filter[status]", query.Status)
	setText(values, "filter[endpoint_id]", query.EndpointID)
	setText(values, "filter[event_id]", query.EventID)
	setText(values, "filter[event_type]", query.EventType)
	setText(values, "filter[correlation_id]", query.CorrelationID)
	setText(values, "filter[created_from]", query.CreatedFrom)
	setText(values, "filter[created_to]", query.CreatedTo)
	return values, nil
}

// setText adds a nonempty string without trimming, quoting or escaping it.
// The session applies canonical percent encoding once after all filters have
// been assembled, preserving exact decimal strings and opaque identifiers.
func setText(values url.Values, key, value string) {
	if value != "" {
		values.Set(key, value)
	}
}

// setNumber omits a zero-valued optional filter and emits positive values
// as base-ten integers. A negative value is an error, preventing the caller
// from accidentally executing a broader query than intended.
func setNumber(values url.Values, key string, value int64) error {
	if value < 0 {
		return validationError(key + " cannot be negative")
	}
	if value > 0 {
		values.Set(key, strconv.FormatInt(value, 10))
	}
	return nil
}
