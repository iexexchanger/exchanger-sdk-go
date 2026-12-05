package exchange

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/verification"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

const routesPath = exchangePath + "/routes"

// Currency identifies a payment currency and its display and precision settings.
type Currency struct {
	ID          int64   `json:"id"`
	Payment     *string `json:"payment"`
	Code        *string `json:"code"`
	Designation *string `json:"designation"`
	SmallCode   *string `json:"small_code"`
	Network     *string `json:"network"`
	NetworkOut  *string `json:"network_out"`
	Decimal     int     `json:"decimal"`
}

// Route describes one exchange direction. Limit and course values are decimal strings.
type Route struct {
	ID         int64              `json:"id"`
	Status     int                `json:"status"`
	IsEnabled  bool               `json:"is_enabled"`
	Name       *string            `json:"name"`
	From       *Currency          `json:"from"`
	To         *Currency          `json:"to"`
	Limits     *RouteLimits       `json:"limits"`
	Rate       *RouteRate         `json:"rate"`
	Features   json.RawMessage    `json:"features"`
	Sorting    map[string]int64   `json:"sorting"`
	Timestamps map[string]*string `json:"timestamps"`
}

// RouteLimits exposes the minimum and maximum amounts on both sides of a direction.
type RouteLimits struct {
	MinGive    *string `json:"min_give"`
	MaxGive    *string `json:"max_give"`
	MinReceive *string `json:"min_receive"`
	MaxReceive *string `json:"max_receive"`
}

// RouteRate reports the advertised rate configuration, which may differ from a quote.
type RouteRate struct {
	Type            string  `json:"type"`
	Course          *string `json:"course"`
	IsTypeRate      bool    `json:"is_type_rate"`
	DefaultTypeRate int     `json:"default_type_rate"`
	// Modes preserves the object or historical empty-array shape returned by the installation.
	Modes json.RawMessage `json:"modes"`
}

// PaymentSystem represents a system available for one or both sides of an exchange.
type PaymentSystem struct {
	ID      int64  `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Payment struct {
		ID      int64   `json:"id"`
		Name    string  `json:"name"`
		Logo    *string `json:"logo"`
		LogoURL *string `json:"logo_url"`
	} `json:"payment"`
	Currency struct {
		ID   int64   `json:"id"`
		Code string  `json:"code"`
		Sign *string `json:"sign"`
	} `json:"currency"`
	Codes struct {
		Letter     *string `json:"letter"`
		Short      *string `json:"short"`
		NetworkIn  *string `json:"network_in"`
		NetworkOut *string `json:"network_out"`
	} `json:"codes"`
	Precision struct {
		AmountDecimal int `json:"amount_decimal"`
	} `json:"precision"`
	Capabilities struct {
		CanGive        bool `json:"can_give"`
		CanReceive     bool `json:"can_receive"`
		IncomeEnabled  int  `json:"income_enabled"`
		OutcomeEnabled int  `json:"outcome_enabled"`
	} `json:"capabilities"`
	Routes struct {
		GiveTo      []PaymentSystemRoute `json:"give_to"`
		ReceiveFrom []PaymentSystemRoute `json:"receive_from"`
	} `json:"routes"`
	Form    json.RawMessage `json:"form"`
	Notices json.RawMessage `json:"notices"`
	Network json.RawMessage `json:"network"`
	Filters struct {
		IDs []int64 `json:"ids"`
	} `json:"filters"`
	Sorting map[string]int64 `json:"sorting"`
}

// PaymentSystemRoute connects the payment system to a direction and currency.
type PaymentSystemRoute struct {
	RouteID    int64 `json:"route_id"`
	CurrencyID int64 `json:"currency_id"`
}

// RouteSnapshot is the server's opaque, signed direction snapshot. Forward the
// complete value to preflight, simulation or creation before it expires.
type RouteSnapshot = json.RawMessage

// RouteDetail contains a direction, the operation form and the matching snapshot.
type RouteDetail struct {
	Route             Route              `json:"route"`
	Operation         json.RawMessage    `json:"operation"`
	Snapshot          RouteSnapshot      `json:"snapshot"`
	OperationContract *OperationContract `json:"operation_contract"`
	Contract          RouteEndpoints     `json:"contract"`
}

// RouteEndpoints describes the published quote, preflight and order entry points.
type RouteEndpoints struct {
	QuoteEndpoint     string   `json:"quote_endpoint"`
	PreflightEndpoint string   `json:"preflight_endpoint"`
	OrderEndpoint     string   `json:"order_endpoint"`
	AmountSide        string   `json:"amount_side"`
	CurrencyFields    []string `json:"currency_fields"`
}

// OperationContract combines route data, the form contract and its signed snapshot.
type OperationContract struct {
	Version   string          `json:"version"`
	Route     Route           `json:"route"`
	Operation json.RawMessage `json:"operation"`
	Snapshot  RouteSnapshot   `json:"snapshot"`
	Contract  OperationTerms  `json:"contract"`
}

// OperationTerms advertises the fields and endpoints used by a route's forms.
type OperationTerms struct {
	RouteEndpoints
	StatusEndpoint              string              `json:"status_endpoint"`
	ActionsEndpoint             string              `json:"actions_endpoint"`
	PaymentInstructionsEndpoint string              `json:"payment_instructions_endpoint"`
	AmountFields                []string            `json:"amount_fields"`
	RequisiteFields             map[string][]string `json:"requisite_fields"`
	Handover                    json.RawMessage     `json:"handover"`
	DynamicFields               DynamicFields       `json:"dynamic_fields"`
	Rate                        OperationRate       `json:"rate"`
	Verification                json.RawMessage     `json:"verification"`
	Files                       OperationFiles      `json:"files"`
}

// OperationRate declares the selectable rate and fee options for an order form.
type OperationRate struct {
	Selector          json.RawMessage `json:"selector"`
	CityPrices        json.RawMessage `json:"city_prices"`
	SelectorFeesTitle *string         `json:"selector_fees_title"`
	SelectorFeesText  *string         `json:"selector_fees_text"`
	SelectorFees      SelectorFees    `json:"selector_fees"`
}

// OperationFiles provides templates for the upload endpoints and receipt availability.
type OperationFiles struct {
	CreateUploadIntentEndpoint string `json:"create_upload_intent_endpoint"`
	CommitUploadIntentEndpoint string `json:"commit_upload_intent_endpoint"`
	OrderFieldUploadEndpoint   string `json:"order_field_upload_endpoint"`
	ReceiptsEndpoint           string `json:"receipts_endpoint"`
	ReceiptsAllowed            bool   `json:"receipts_allowed"`
}

// RouteCapabilitiesResult wraps the direction's capabilities envelope result.
type RouteCapabilitiesResult struct {
	Capabilities Capabilities `json:"capabilities"`
}

// Capabilities describes the actions, field requirements and current snapshot for a direction.
type Capabilities struct {
	Version           string                       `json:"version"`
	RouteID           int64                        `json:"route_id"`
	Status            json.RawMessage              `json:"status"`
	Actions           map[string]CapabilityAction  `json:"actions"`
	Amounts           json.RawMessage              `json:"amounts"`
	Rate              CapabilityRate               `json:"rate"`
	Fields            []CapabilityField            `json:"fields"`
	DynamicFields     DynamicFields                `json:"dynamic_fields"`
	Requirements      *verification.RequirementSet `json:"requirements"`
	Files             CapabilityFiles              `json:"files"`
	Endpoints         map[string]string            `json:"endpoints"`
	Snapshot          RouteSnapshot                `json:"snapshot"`
	OperationContract *OperationContract           `json:"operation_contract"`
}

// CapabilityAction separates availability on the direction from authorization of the current key.
type CapabilityAction struct {
	Available         bool     `json:"available"`
	Authorized        *bool    `json:"authorized"`
	Method            string   `json:"method"`
	Endpoint          string   `json:"endpoint"`
	Scope             string   `json:"scope"`
	RequiredScopesAny []string `json:"required_scopes_any"`
}

// CapabilityRate contains the fee selection rules advertised for the direction.
type CapabilityRate struct {
	Selectable   bool            `json:"selectable"`
	Default      RateMode        `json:"default"`
	Selector     json.RawMessage `json:"selector"`
	Modes        json.RawMessage `json:"modes"`
	CityPrices   json.RawMessage `json:"city_prices"`
	SelectorFees SelectorFees    `json:"selector_fees"`
}

// CapabilityField describes a required or conditional input in the route contract.
type CapabilityField struct {
	Key          string          `json:"key"`
	Required     bool            `json:"required"`
	Type         string          `json:"type"`
	Source       string          `json:"source"`
	Aliases      []string        `json:"aliases"`
	Alternatives []string        `json:"alternatives"`
	Allowed      json.RawMessage `json:"allowed"`
	Schema       json.RawMessage `json:"schema"`
}

// CapabilityFiles lists available upload purposes and endpoints for this route.
type CapabilityFiles struct {
	SupportedPurposes        []string `json:"supported_purposes"`
	UploadIntentEndpoint     string   `json:"upload_intent_endpoint"`
	OrderFieldUploadEndpoint *string  `json:"order_field_upload_endpoint"`
	ReceiptsEndpoint         *string  `json:"receipts_endpoint"`
	ReceiptsAllowed          bool     `json:"receipts_allowed"`
}

// DynamicFields groups installation-defined fields by the request object in which they are submitted.
type DynamicFields struct {
	DirectionFields    []DynamicField    `json:"direction_fields"`
	FieldsIn           []DynamicField    `json:"fields_in"`
	FieldsOut          []DynamicField    `json:"fields_out"`
	UserFields         []DynamicField    `json:"user_fields"`
	CheckboxAgreements []json.RawMessage `json:"checkbox_agreements"`
}

// DynamicField describes a custom form input, its options and any upload policy.
type DynamicField struct {
	Key                 string             `json:"key"`
	Type                string             `json:"type"`
	Required            bool               `json:"required"`
	ShowLabel           *bool              `json:"show_label"`
	Label               *string            `json:"label"`
	Placeholder         *string            `json:"placeholder"`
	Description         *string            `json:"description"`
	Example             *string            `json:"example"`
	ContentType         *string            `json:"content_type"`
	Validation          *FieldValidation   `json:"validation"`
	DisplayScanQR       *bool              `json:"display_scan_qr"`
	Mask                *string            `json:"mask"`
	MaskPlaceholder     *string            `json:"mask_placeholder"`
	WalletValidatorType *string            `json:"wallet_validator_type"`
	Options             []json.RawMessage  `json:"options"`
	File                *DynamicFilePolicy `json:"file"`
	Upload              *FieldUploadTarget `json:"upload"`
}

// FieldValidation lists the published hints for validating one field locally.
type FieldValidation struct {
	MinLength               *int     `json:"min_length"`
	MaxLength               *int     `json:"max_length"`
	ErrorMessage            *string  `json:"error_message"`
	RemoveSpaces            *bool    `json:"remove_spaces"`
	HasValidatorCombination *bool    `json:"has_validator_combination"`
	ShowCardBrand           *bool    `json:"show_card_brand"`
	QRWalletSchemes         []string `json:"qr_wallet_schemes"`
}

// DynamicFilePolicy declares the supported files and limits for one custom field.
type DynamicFilePolicy struct {
	AllowedTypes      []string `json:"allowed_types"`
	AllowedExtensions []string `json:"allowed_extensions"`
	Accept            string   `json:"accept"`
	MaxFileSizeMB     *float64 `json:"max_file_size_mb"`
	MaxFiles          *int     `json:"max_files"`
}

// FieldUploadTarget identifies where a route's custom file field accepts uploads.
type FieldUploadTarget struct {
	Endpoint    string     `json:"endpoint"`
	DirectionID int64      `json:"direction_id"`
	FieldID     int64      `json:"field_id"`
	Scope       string     `json:"scope"`
	Group       FieldGroup `json:"group"`
}

// FieldGroup selects the request section containing a custom order field.
type FieldGroup string

const (
	// FieldGroupIn selects a field on the giving side.
	FieldGroupIn FieldGroup = "in"
	// FieldGroupOut selects a field on the receiving side.
	FieldGroupOut FieldGroup = "out"
	// FieldGroupDirection selects a field shared by the direction.
	FieldGroupDirection FieldGroup = "direction"
	// FieldGroupUser selects a field associated with the order owner.
	FieldGroupUser FieldGroup = "user"
)

// FieldUpload contains the one-time token and the metadata of a custom field upload.
type FieldUpload struct {
	Token     string `json:"token"`
	PublicID  string `json:"public_id"`
	Name      string `json:"name"`
	Extension string `json:"extension"`
	MIMEType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	ExpiresAt string `json:"expires_at"`
}

// FieldUploadResult wraps the uploaded file metadata.
type FieldUploadResult struct {
	File FieldUpload `json:"file"`
}

// Routes lists exchange directions using the API's pagination, filter and sort query fields.
// An empty list is valid; a member without a positive route ID is not.
func (c *Client) Routes(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Route], error) {
	response, err := httpclient.Do[[]Route](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: routesPath, Signed: true, Query: query, Options: api.ResolveOptions(options...),
		MaxResultItems: httpclient.MaxPageItems,
	})
	if err != nil {
		return response, err
	}
	for _, route := range response.Result {
		if route.ID <= 0 {
			return api.Response[[]Route]{}, &api.ProtocolError{
				Reason: "invalid routes result", Metadata: response.Metadata,
			}
		}
	}
	return response, nil
}

// PaymentSystems lists payment systems and their available directions. Empty
// lists and zero-valued display settings are valid, but each member needs an ID.
func (c *Client) PaymentSystems(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]PaymentSystem], error) {
	response, err := httpclient.Do[[]PaymentSystem](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: exchangePath + "/payment-systems", Signed: true, Query: query, Options: api.ResolveOptions(options...),
		MaxResultItems: httpclient.MaxPageItems,
	})
	if err != nil {
		return response, err
	}
	for _, system := range response.Result {
		if system.ID <= 0 || system.Type != "payment_system" {
			return api.Response[[]PaymentSystem]{}, &api.ProtocolError{
				Reason: "invalid payment systems result", Metadata: response.Metadata,
			}
		}
	}
	return response, nil
}

// Route reads a direction by its numeric ID. A success result without a
// positive route identity is reported as a protocol error.
func (c *Client) Route(ctx context.Context, routeID int64, options ...api.RequestOptions) (api.Response[Route], error) {
	response, err := httpclient.Do[Route](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: routesPath + "/" + numericSegment(routeID), Signed: true, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	if response.Result.ID <= 0 {
		return api.Response[Route]{}, &api.ProtocolError{
			Reason: "invalid route result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// RouteDetails reads the operation contract, route data and snapshot by direction ID.
// It reports a protocol error if the success result lacks a usable route or snapshot.
func (c *Client) RouteDetails(ctx context.Context, routeID int64, options ...api.RequestOptions) (api.Response[RouteDetail], error) {
	response, err := httpclient.Do[RouteDetail](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: routesPath + "/" + numericSegment(routeID) + "/details", Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateRouteDetail(response, err)
}

// RouteDetailsByPair resolves a direction using the documented ID or currency query fields.
// It reports a protocol error if the success result lacks a usable route or snapshot.
func (c *Client) RouteDetailsByPair(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[RouteDetail], error) {
	response, err := httpclient.Do[RouteDetail](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: routesPath + "/details", Signed: true, Query: query, Options: api.ResolveOptions(options...),
	})
	return validateRouteDetail(response, err)
}

// RouteDetailsByCurrencyIDs reads the direction whose give and receive currency IDs match the path.
// It reports a protocol error if the success result lacks a usable route or snapshot.
func (c *Client) RouteDetailsByCurrencyIDs(ctx context.Context, fromID, toID int64, options ...api.RequestOptions) (api.Response[RouteDetail], error) {
	response, err := httpclient.Do[RouteDetail](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: routesPath + "/" + numericSegment(fromID) + "/" + numericSegment(toID) + "/details",
		Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateRouteDetail(response, err)
}

// validateRouteDetail rejects a successful response that lacks a usable route
// identity or the server snapshot needed for the next operation.
func validateRouteDetail(response api.Response[RouteDetail], err error) (api.Response[RouteDetail], error) {
	if err != nil {
		return response, err
	}
	if response.Result.Route.ID <= 0 || !validRouteSnapshot(response.Result.Snapshot, response.Result.Route.ID) {
		return api.Response[RouteDetail]{}, &api.ProtocolError{
			Reason: "invalid route detail result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// validRouteSnapshot checks the required fields of the opaque server snapshot
// without rewriting its bytes or interpreting its signature.
func validRouteSnapshot(raw RouteSnapshot, routeID int64) bool {
	var snapshot struct {
		Version         string `json:"version"`
		RouteID         int64  `json:"route_id"`
		Hash            string `json:"hash"`
		ExpirySignature string `json:"expiry_signature"`
		GeneratedAt     string `json:"generated_at"`
		ExpiresAt       string `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return false
	}
	return snapshot.Version != "" && snapshot.RouteID == routeID &&
		snapshot.Hash != "" && snapshot.ExpirySignature != "" &&
		snapshot.GeneratedAt != "" && snapshot.ExpiresAt != ""
}

// RouteCapabilities describes the allowed operations and fields for a direction.
// It rejects a success result without the matrix fields and signed snapshot.
func (c *Client) RouteCapabilities(ctx context.Context, routeID int64, options ...api.RequestOptions) (api.Response[RouteCapabilitiesResult], error) {
	response, err := httpclient.Do[RouteCapabilitiesResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: routesPath + "/" + numericSegment(routeID) + "/capabilities", Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateRouteCapabilities(response, err)
}

// RouteCapabilitiesByCurrencyIDs resolves capabilities from the ordered give
// and receive currency IDs and validates the returned matrix and snapshot.
func (c *Client) RouteCapabilitiesByCurrencyIDs(ctx context.Context, fromID, toID int64, options ...api.RequestOptions) (api.Response[RouteCapabilitiesResult], error) {
	response, err := httpclient.Do[RouteCapabilitiesResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: routesPath + "/" + numericSegment(fromID) + "/" + numericSegment(toID) + "/capabilities",
		Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateRouteCapabilities(response, err)
}

// validateRouteCapabilities distinguishes a genuine disabled or empty matrix
// from absent required objects and arrays in a malformed success result.
func validateRouteCapabilities(response api.Response[RouteCapabilitiesResult], err error) (api.Response[RouteCapabilitiesResult], error) {
	if err != nil {
		return response, err
	}
	capabilities := response.Result.Capabilities
	if capabilities.Version == "" || capabilities.RouteID <= 0 ||
		!isJSONObject(capabilities.Status) || capabilities.Actions == nil ||
		!isJSONObject(capabilities.Amounts) || capabilities.Rate.SelectorFees.Mode == "" ||
		capabilities.Rate.SelectorFees.Options == nil || capabilities.Fields == nil ||
		capabilities.Endpoints == nil || !validRouteSnapshot(capabilities.Snapshot, capabilities.RouteID) {
		return api.Response[RouteCapabilitiesResult]{}, &api.ProtocolError{
			Reason: "invalid route capabilities result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// isJSONObject accepts an empty JSON object while rejecting missing, null or
// array values for a required object-shaped capability field.
func isJSONObject(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	return json.Unmarshal(raw, &object) == nil && object != nil
}

// UploadFieldFile uploads one file to a route field. Include the returned token
// in the array of file tokens for that field when preparing or creating the order.
// Missing tokens or public file IDs in a success result are protocol errors.
func (c *Client) UploadFieldFile(ctx context.Context, routeID int64, group FieldGroup, fieldID int64, file api.Upload, options ...api.RequestOptions) (api.Response[FieldUploadResult], error) {
	escapedGroup, err := httpclient.EscapePathSegment(string(group))
	if err != nil {
		return api.Response[FieldUploadResult]{}, err
	}
	path := routesPath + "/" + numericSegment(routeID) + "/fields/" + escapedGroup + "/" + numericSegment(fieldID) + "/files"
	response, err := httpclient.Do[FieldUploadResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: path, Signed: true, File: &file, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	if response.Result.File.Token == "" || response.Result.File.PublicID == "" ||
		response.Result.File.SizeBytes < 0 || !hasRequiredFieldUploadMetadata(response.RawResult) {
		return api.Response[FieldUploadResult]{}, &api.ProtocolError{
			Reason: "invalid field upload result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// hasRequiredFieldUploadMetadata distinguishes absent or null metadata from
// valid empty strings and a zero-byte upload where the wire schema permits them.
func hasRequiredFieldUploadMetadata(raw json.RawMessage) bool {
	var result struct {
		File map[string]json.RawMessage `json:"file"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.File == nil {
		return false
	}
	for _, name := range []string{"token", "public_id", "name", "extension", "mime_type", "size_bytes", "expires_at"} {
		value, present := result.File[name]
		if !present || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return false
		}
	}
	return true
}
