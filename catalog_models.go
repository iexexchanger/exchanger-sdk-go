package exchanger

import (
	"encoding/json"
)

// RouteCapabilityAction describes one route operation and the scopes that can
// authorize it.
//
// An available operation can still be unavailable to the current token.
type RouteCapabilityAction struct {
	Available         bool     `json:"available"`
	Authorized        *bool    `json:"authorized"`
	Method            string   `json:"method"`
	Endpoint          string   `json:"endpoint"`
	Scope             string   `json:"scope"`
	RequiredScopesAny []string `json:"required_scopes_any"`
}

// CityHandoverOffice identifies a cash collection point.
//
// Submit its ID and show the supplied name and address to the customer.
type CityHandoverOffice struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

// CityHandoverConfiguration describes the delivery methods and offices available
// in a city.
//
// Offer only methods the installation explicitly enables.
type CityHandoverConfiguration struct {
	Enabled            bool                 `json:"enabled"`
	Methods            []string             `json:"methods"`
	CourierDescription string               `json:"courier_description"`
	Offices            []CityHandoverOffice `json:"offices"`
}

// CityDetails combines local exchange instructions with cash handover choices.
//
// Use the entry for the city selected by the customer.
type CityDetails struct {
	Information *string                   `json:"information"`
	Handover    CityHandoverConfiguration `json:"handover"`
}

// PaymentSystemPayment supplies the display name and logo for a payment method.
//
// Use its ID to distinguish providers sharing the same currency.
type PaymentSystemPayment struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	Logo    *string `json:"logo"`
	LogoURL *string `json:"logo_url"`
}

// PaymentSystemCurrency provides the base currency identity behind a payment
// method.
//
// The currency sign is intended for display beside an amount.
type PaymentSystemCurrency struct {
	ID   int64   `json:"id"`
	Code string  `json:"code"`
	Sign *string `json:"sign"`
}

// PaymentSystemCodes identifies the currency and network on each side of an
// exchange.
//
// Use the outgoing network when collecting the recipient's address.
type PaymentSystemCodes struct {
	Letter     *string `json:"letter"`
	Short      *string `json:"short"`
	NetworkIn  *string `json:"network_in"`
	NetworkOut *string `json:"network_out"`
}

// PaymentSystemPrecision defines how many decimal places the payment method
// accepts.
//
// Check the customer's input before quoting instead of rounding it silently.
type PaymentSystemPrecision struct {
	AmountDecimal int64 `json:"amount_decimal"`
}

// PaymentSystemCapabilities separates configured deposit and withdrawal settings
// from current give and receive availability.
//
// A configured method can have no usable routes.
type PaymentSystemCapabilities struct {
	CanGive        bool  `json:"can_give"`
	CanReceive     bool  `json:"can_receive"`
	IncomeEnabled  int64 `json:"income_enabled"`
	OutcomeEnabled int64 `json:"outcome_enabled"`
}

// RouteLink connects a currency to the route serving one direction.
//
// The containing list determines whether the currency is the source or the
// destination.
type RouteLink struct {
	RouteID    int64 `json:"route_id"`
	CurrencyID int64 `json:"currency_id"`
}

// PaymentSystemRoutes lists the exchange directions that connect to this payment
// method.
//
// Choose the outgoing or incoming collection according to the customer's
// selection.
type PaymentSystemRoutes struct {
	GiveTo      []RouteLink `json:"give_to"`
	ReceiveFrom []RouteLink `json:"receive_from"`
}

// PaymentSystemFilters groups the identifiers the installation exposes for catalog
// filtering.
//
// Retain the published values when narrowing the route search.
type PaymentSystemFilters struct {
	Ids []int64 `json:"ids"`
}

// PaymentSystem describes a payment method in the route catalog.
//
// Use the directional capabilities to decide where it can appear in a currency
// picker.
type PaymentSystem struct {
	ID           int64                     `json:"id"`
	Type         string                    `json:"type"`
	Name         string                    `json:"name"`
	Payment      PaymentSystemPayment      `json:"payment"`
	Currency     PaymentSystemCurrency     `json:"currency"`
	Codes        PaymentSystemCodes        `json:"codes"`
	Precision    PaymentSystemPrecision    `json:"precision"`
	Capabilities PaymentSystemCapabilities `json:"capabilities"`
	Routes       PaymentSystemRoutes       `json:"routes"`
	Form         json.RawMessage           `json:"form"`
	Notices      json.RawMessage           `json:"notices"`
	Network      json.RawMessage           `json:"network"`
	Filters      PaymentSystemFilters      `json:"filters"`
	Sorting      Dictionary[int64]         `json:"sorting"`
}

// CurrencySummary describes one side of a route with its payment system, network
// and display precision.
//
// Equal currency codes can refer to different networks.
type CurrencySummary struct {
	ID          int64   `json:"id"`
	Payment     *string `json:"payment"`
	Code        *string `json:"code"`
	Designation *string `json:"designation"`
	SmallCode   *string `json:"small_code"`
	Network     *string `json:"network"`
	NetworkOut  *string `json:"network_out"`
	Decimal     int64   `json:"decimal"`
}

// ExchangeRouteLimits bounds the permitted amounts on both sides of a route.
//
// Each limit uses the currency and precision of its own side.
type ExchangeRouteLimits struct {
	MinGive    *string `json:"min_give"`
	MaxGive    *string `json:"max_give"`
	MinReceive *string `json:"min_receive"`
	MaxReceive *string `json:"max_receive"`
}

// ExchangeRouteRateMode describes one price option in the route picker.
// Show the fee as supplied, including any sign or percentage suffix. A nil
// fee means the route did not publish an adjustment for this mode.
type ExchangeRouteRateMode struct {
	Fee         *string `json:"fee"`
	IsDisplayed bool    `json:"is_displayed"`
}

// ExchangeRouteRate describes how the route prices an exchange. Default
// applies when QuoteInput.TypeRate is empty. A selectable rate publishes
// both "fixed" and "floating" in Modes. Otherwise the map is empty.
type ExchangeRouteRate struct {
	Selectable bool                             `json:"selectable"`
	Default    string                           `json:"default"`
	Course     *string                          `json:"course"`
	Modes      map[string]ExchangeRouteRateMode `json:"modes"`
}

// ExchangeRoute identifies one directed exchange between two payment systems.
//
// Check availability and limits before allowing the customer to select it.
type ExchangeRoute struct {
	ID         int64               `json:"id"`
	Status     int64               `json:"status"`
	IsEnabled  bool                `json:"is_enabled"`
	Name       *string             `json:"name"`
	From       CurrencySummary     `json:"from"`
	To         CurrencySummary     `json:"to"`
	Limits     ExchangeRouteLimits `json:"limits"`
	Rate       ExchangeRouteRate   `json:"rate"`
	Features   json.RawMessage     `json:"features"`
	Sorting    Dictionary[int64]   `json:"sorting"`
	Timestamps json.RawMessage     `json:"timestamps"`
}

// RouteAttributes contains settings for the selected operation, including any
// location-specific instructions.
//
// Resolve the customer's city before showing handover choices.
type RouteAttributes struct {
	CityDetail Dictionary[CityDetails] `json:"city_detail"`
}

// RouteOperation groups operation-specific attributes returned alongside a
// resolved direction.
//
// Use the city data here when constructing a cash exchange form.
type RouteOperation struct {
	Attributes RouteAttributes `json:"attributes"`
}

// FieldCondition makes a field mandatory when another answer matches a particular
// stored value.
//
// Compare strings exactly so leading zeroes remain significant.
type FieldCondition struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// FieldValidation describes text length, masking and wallet validation hints for a
// field.
//
// Local checks can guide input while preflight applies the current server rules.
type FieldValidation struct {
	MinLength               int64    `json:"min_length"`
	MaxLength               int64    `json:"max_length"`
	ErrorMessage            string   `json:"error_message"`
	RemoveSpaces            bool     `json:"remove_spaces"`
	HasValidatorCombination bool     `json:"has_validator_combination"`
	ShowCardBrand           bool     `json:"show_card_brand"`
	QRWalletSchemes         []string `json:"qr_wallet_schemes"`
}

// FieldOption pairs the caption shown to the customer with its submitted value.
//
// Preserve the value verbatim even when it looks numeric.
type FieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ExchangeDynamicFieldFile specifies which files an exchange field accepts,
// including type and count restrictions.
//
// Check these rules before sending an upload.
type ExchangeDynamicFieldFile struct {
	AllowedTypes      []string `json:"allowed_types"`
	AllowedExtensions []string `json:"allowed_extensions"`
	Accept            string   `json:"accept"`
	MaxFileSizeMB     *int64   `json:"max_file_size_mb"`
	MaxFiles          *int64   `json:"max_files"`
}

// FieldUploadTarget identifies where to upload a file for a particular route
// field.
//
// Keep the route, field and group together when using its upload token.
type FieldUploadTarget struct {
	Endpoint    string `json:"endpoint"`
	DirectionID int64  `json:"direction_id"`
	FieldID     int64  `json:"field_id"`
	Scope       string `json:"scope"`
	Group       string `json:"group"`
}

// ExchangeDynamicField describes a single customer input.
//
// Submit its key and the original option value, and evaluate conditional
// requirements within the same group.
type ExchangeDynamicField struct {
	Key                 string                   `json:"key"`
	Type                string                   `json:"type"`
	Required            bool                     `json:"required"`
	RequiredWhen        *FieldCondition          `json:"required_when"`
	ShowLabel           bool                     `json:"show_label"`
	Label               string                   `json:"label"`
	Placeholder         string                   `json:"placeholder"`
	Description         string                   `json:"description"`
	Example             string                   `json:"example"`
	ContentType         string                   `json:"content_type"`
	Validation          FieldValidation          `json:"validation"`
	DisplayScanQR       bool                     `json:"display_scan_qr"`
	Mask                string                   `json:"mask"`
	MaskPlaceholder     string                   `json:"mask_placeholder"`
	WalletValidatorType string                   `json:"wallet_validator_type"`
	Options             []FieldOption            `json:"options"`
	File                ExchangeDynamicFieldFile `json:"file"`
	Upload              FieldUploadTarget        `json:"upload"`
}

// ExchangeDynamicFields groups route inputs by sender, recipient, direction and
// customer.
//
// Keep the groups separate when transferring answers to an order.
type ExchangeDynamicFields struct {
	DirectionFields    []ExchangeDynamicField `json:"direction_fields"`
	FieldsIn           []ExchangeDynamicField `json:"fields_in"`
	FieldsOut          []ExchangeDynamicField `json:"fields_out"`
	UserFields         []ExchangeDynamicField `json:"user_fields"`
	CheckboxAgreements []json.RawMessage      `json:"checkbox_agreements"`
}

// FeeOption describes a charge the customer may select.
//
// Present its label and description, then use the ID and scope when quoting.
type FeeOption struct {
	ID          int64  `json:"id"`
	Scope       string `json:"scope"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ExchangeSelectorFees lists the permitted charges and the selection mode for this
// quote.
//
// The server prices the selected options during calculation.
type ExchangeSelectorFees struct {
	Mode    string      `json:"mode"`
	Options []FeeOption `json:"options"`
}

// RateRules specifies how charges can be selected during pricing.
//
// Use the option identifiers published for this route to construct the quote.
// Description carries an optional installation-specific explanation.
type RateRules struct {
	Description  *string              `json:"description"`
	SelectorFees ExchangeSelectorFees `json:"selector_fees"`
}

// FileRules lists the file operations associated with a route.
//
// Check whether receipts are allowed before offering proof of payment.
type FileRules struct {
	CreateUploadIntentEndpoint string `json:"create_upload_intent_endpoint"`
	CommitUploadIntentEndpoint string `json:"commit_upload_intent_endpoint"`
	OrderFieldUploadEndpoint   string `json:"order_field_upload_endpoint"`
	ReceiptsEndpoint           string `json:"receipts_endpoint"`
	ReceiptsAllowed            bool   `json:"receipts_allowed"`
}

// OperationRules groups the route's input fields, fee choices and file rules
// with the endpoints for each step of checkout. Use AmountSide and
// CurrencyFields to present the amount in the correct currency.
type OperationRules struct {
	DynamicFields     ExchangeDynamicFields `json:"dynamic_fields"`
	Rate              RateRules             `json:"rate"`
	Files             FileRules             `json:"files"`
	QuoteEndpoint     string                `json:"quote_endpoint"`
	PreflightEndpoint string                `json:"preflight_endpoint"`
	OrderEndpoint     string                `json:"order_endpoint"`
	AmountSide        string                `json:"amount_side"`
	CurrencyFields    []string              `json:"currency_fields"`
}

// OperationContract binds the resolved route and form rules to a signed
// snapshot. [Catalog.Resolve] returns this contract directly. Compare it
// with the contract in preflight before submitting an order, especially
// after the customer edits the draft.
type OperationContract struct {
	Version   string         `json:"version"`
	Route     ExchangeRoute  `json:"route"`
	Operation RouteOperation `json:"operation"`
	Snapshot  RouteSnapshot  `json:"snapshot"`
	Contract  OperationRules `json:"contract"`
}

// FeeSelection describes the fee choices presented by the route form.
//
// Respect its single or multiple selection mode when collecting customer input.
type FeeSelection struct {
	Mode    string      `json:"mode"`
	Options []FeeOption `json:"options"`
	Title   *string     `json:"title"`
	Text    *string     `json:"text"`
}

// RouteCapabilitiesRate carries the route's explanation of its rate choices
// and the separate set of optional charges. A nil Modes map means that the
// server omitted the choices. An empty map explicitly reports a single rate.
// Selectable and Default may also be omitted independently.
type RouteCapabilitiesRate struct {
	Selectable   *bool                            `json:"selectable"`
	Default      *string                          `json:"default"`
	Modes        map[string]ExchangeRouteRateMode `json:"modes"`
	Description  *string                          `json:"description"`
	SelectorFees FeeSelection                     `json:"selector_fees"`
}

// RouteCapabilityField identifies the request key and validation rules for
// one checkout field. Use Source to place the control in the correct group
// and submit the answer under Key exactly as supplied.
type RouteCapabilityField struct {
	Key          string            `json:"key"`
	Required     bool              `json:"required"`
	Type         string            `json:"type"`
	Source       string            `json:"source"`
	Alternatives []string          `json:"alternatives"`
	Allowed      []json.RawMessage `json:"allowed"`
	Schema       json.RawMessage   `json:"schema"`
}

// RouteCapabilitiesFiles lists supported file purposes and available upload
// endpoints.
//
// Receipt support can differ between routes on the same installation.
type RouteCapabilitiesFiles struct {
	SupportedPurposes        []string `json:"supported_purposes"`
	UploadIntentEndpoint     string   `json:"upload_intent_endpoint"`
	OrderFieldUploadEndpoint *string  `json:"order_field_upload_endpoint"`
	ReceiptsEndpoint         *string  `json:"receipts_endpoint"`
	ReceiptsAllowed          bool     `json:"receipts_allowed"`
}

// RouteCapabilitiesEndpoints provides the polling endpoints for order and payment
// progress.
//
// The two report different states and can advance independently.
type RouteCapabilitiesEndpoints struct {
	StatusSummary string `json:"status_summary"`
	PaymentStatus string `json:"payment_status"`
}

// RouteCapabilities combines route limits, available operations, input
// requirements and upload rules.
//
// Check both availability and authorization before offering an action to the
// customer.
type RouteCapabilities struct {
	Version           string                            `json:"version"`
	RouteID           int64                             `json:"route_id"`
	Status            json.RawMessage                   `json:"status"`
	Actions           Dictionary[RouteCapabilityAction] `json:"actions"`
	Amounts           json.RawMessage                   `json:"amounts"`
	Rate              RouteCapabilitiesRate             `json:"rate"`
	Fields            []RouteCapabilityField            `json:"fields"`
	DynamicFields     ExchangeDynamicFields             `json:"dynamic_fields"`
	Requirements      VerificationRequirements          `json:"requirements"`
	Files             RouteCapabilitiesFiles            `json:"files"`
	Endpoints         RouteCapabilitiesEndpoints        `json:"endpoints"`
	Snapshot          RouteSnapshot                     `json:"snapshot"`
	OperationContract OperationContract                 `json:"operation_contract"`
}

// CapabilityReport wraps the current capabilities of one resolved direction.
//
// Pass the same route ID to pricing after choosing a permitted operation.
type CapabilityReport struct {
	Capabilities RouteCapabilities `json:"capabilities"`
}
