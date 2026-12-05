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

const ownedOrdersPath = "/private/orders"

// Order represents a single exchange owned by the configured API account.
type Order struct {
	ID           int64           `json:"id"`
	PublicID     string          `json:"public_id"`
	TrackingID   *string         `json:"tracking_id"`
	CashHandover *CashHandover   `json:"cash_handover"`
	Status       OrderState      `json:"status"`
	Amounts      OrderAmounts    `json:"amounts"`
	Currencies   OrderCurrencies `json:"currencies"`
	Direction    OrderDirection  `json:"direction"`
	Customer     OrderCustomer   `json:"customer"`
	Payment      OrderPayment    `json:"payment"`
	Flags        OrderFlags      `json:"flags"`
	Timestamps   OrderTimestamps `json:"timestamps"`
}

// OrderIdentity carries the public order identifiers used for response correlation.
type OrderIdentity struct {
	PublicID   string  `json:"public_id"`
	TrackingID *string `json:"tracking_id"`
}

// CashHandover records the selected transfer terms at order creation. Address,
// when present, is customer data and should be handled as such.
type CashHandover struct {
	Version         int     `json:"version"`
	Method          string  `json:"method"`
	DirectionCityID int64   `json:"direction_city_id"`
	CityID          int64   `json:"city_id"`
	OfficeID        *int64  `json:"office_id"`
	OfficeName      *string `json:"office_name"`
	Address         *string `json:"address"`
}

// OrderAmounts contains exact decimal strings for the amounts and applied rate.
type OrderAmounts struct {
	Give                  string  `json:"give"`
	Receive               string  `json:"receive"`
	Rate                  *string `json:"rate"`
	GiveWithCommission    *string `json:"give_with_commission"`
	ReceiveWithCommission *string `json:"receive_with_commission"`
}

// OrderCurrencies gives the available currency details for each order side.
type OrderCurrencies struct {
	From *Currency `json:"from"`
	To   *Currency `json:"to"`
}

// OrderDirection is the direction reference retained with the order.
type OrderDirection struct {
	ID   *int64  `json:"id"`
	Name *string `json:"name"`
}

// OrderCustomer contains customer-specific information visible to the order owner.
type OrderCustomer struct {
	Email         *string `json:"email"`
	Phone         *string `json:"phone"`
	FromRequisite *string `json:"from_requisite"`
	ToRequisite   *string `json:"to_requisite"`
}

// OrderFlags records properties used to determine the order's current behavior.
type OrderFlags struct {
	IsArchive          bool `json:"is_archive"`
	IsFrozen           bool `json:"is_frozen"`
	IsNewUser          bool `json:"is_new_user"`
	IsAutoCheckPayment bool `json:"is_auto_check_payment"`
}

// OrderTimestamps identifies the principal lifecycle transitions in server time.
type OrderTimestamps struct {
	CreatedAt   *string `json:"created_at"`
	UpdatedAt   *string `json:"updated_at"`
	StartedAt   *string `json:"started_at"`
	CompletedAt *string `json:"completed_at"`
	ArchivedAt  *string `json:"archived_at"`
}

// OrderState exposes the stable status key and its localized description.
type OrderState struct {
	ID            int64   `json:"id"`
	Key           string  `json:"key"`
	Name          string  `json:"name"`
	Reason        *string `json:"reason"`
	IsFinal       bool    `json:"is_final"`
	IsPaymentFlow bool    `json:"is_payment_flow"`
	IsProblem     bool    `json:"is_problem"`
}

// OrderStatusItem augments an order state with rendering and sort information.
type OrderStatusItem struct {
	OrderState
	Color                 *string `json:"color"`
	Class                 *string `json:"class"`
	AllowsOperatorActions bool    `json:"allows_operator_actions"`
	Sorting               int     `json:"sorting"`
}

// OrderStatuses wraps the installation's localized public status dictionary.
type OrderStatuses struct {
	Statuses []OrderStatusItem `json:"statuses"`
}

// OrderResult wraps an order returned by a state-changing operation.
type OrderResult struct {
	Order Order `json:"order"`
}

// OrderStatus contains the full order and its current status.
type OrderStatus struct {
	Status OrderState `json:"status"`
	Order  Order      `json:"order"`
}

// OrderStatusSummary contains the minimum information needed for status polling.
type OrderStatusSummary struct {
	Order     OrderIdentity `json:"order"`
	Status    OrderState    `json:"status"`
	UpdatedAt *string       `json:"updated_at"`
}

// OrderActionsResult wraps the state machine and actions for the order.
type OrderActionsResult struct {
	Actions OrderActions `json:"actions"`
}

// OrderActions identifies transitions and requests available in the current state.
type OrderActions struct {
	Status         json.RawMessage             `json:"status"`
	AllowedActions map[string]OrderAction      `json:"allowed_actions"`
	Transitions    []OrderTransition           `json:"transitions"`
	Requirements   verification.RequirementSet `json:"requirements"`
}

// OrderAction describes whether a caller may perform one advertised action.
type OrderAction struct {
	Allowed    bool            `json:"allowed"`
	Authorized *bool           `json:"authorized"`
	Reason     *string         `json:"reason"`
	Method     string          `json:"method"`
	Endpoint   string          `json:"endpoint"`
	Payload    json.RawMessage `json:"payload"`
}

// OrderTransition identifies a status reachable by the server's state machine.
type OrderTransition struct {
	ID  int64  `json:"id"`
	Key string `json:"key"`
}

// ConfirmationType identifies the payment state reported by the order owner.
type ConfirmationType string

const (
	// ConfirmPaid reports that the owner has submitted payment.
	ConfirmPaid ConfirmationType = "paid"
	// ConfirmUnpaid reports that payment was not submitted.
	ConfirmUnpaid ConfirmationType = "unpaid"
)

// ConfirmRequest records the owner's payment declaration.
type ConfirmRequest struct {
	Type ConfirmationType `json:"type"`

	// Deprecated: Attach payment documents with AttachReceipt.
	IncomeCode string `json:"income_code,omitempty"`
}

// PublicStatuses reads the status dictionary without sending credentials.
func (c *OrdersClient) PublicStatuses(ctx context.Context, options ...api.RequestOptions) (api.Response[OrderStatuses], error) {
	response, err := httpclient.Do[OrderStatuses](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: "/public/orders/statuses", Options: api.ResolveOptions(options...),
	})
	return validateOrderStatuses(response, err)
}

// Statuses reads the status dictionary through the signed account endpoint.
func (c *OrdersClient) Statuses(ctx context.Context, options ...api.RequestOptions) (api.Response[OrderStatuses], error) {
	response, err := httpclient.Do[OrderStatuses](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: ownedOrdersPath + "/statuses", Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateOrderStatuses(response, err)
}

// List retrieves the account's orders with the selected filter, sort and pagination fields.
func (c *OrdersClient) List(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Order], error) {
	response, err := httpclient.Do[[]Order](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: ownedOrdersPath, Signed: true, Query: query, Options: api.ResolveOptions(options...),
		MaxResultItems: httpclient.MaxPageItems,
	})
	if err != nil {
		return response, err
	}
	for _, order := range response.Result {
		if !validOrderIdentity(order) {
			return api.Response[[]Order]{}, invalidOrderResult(response.Metadata)
		}
	}
	return response, nil
}

// Owned reads one order through the account order endpoint.
func (c *OrdersClient) Owned(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[Order], error) {
	path, err := orderPath(ownedOrdersPath, order)
	if err != nil {
		return api.Response[Order]{}, err
	}
	response, err := httpclient.Do[Order](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path, Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateOrderRead(response, err)
}

// Get reads an order by database ID, public ID or tracking ID.
func (c *OrdersClient) Get(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[Order], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[Order]{}, err
	}
	response, err := httpclient.Do[Order](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path, Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateOrderRead(response, err)
}

// Preflight validates the supplied order fields and snapshot without creating the order.
func (c *OrdersClient) Preflight(ctx context.Context, input OrderRequest, options ...api.RequestOptions) (api.Response[PreflightResult], error) {
	response, err := httpclient.Do[PreflightResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: ordersPath + "/preflight", Signed: true, Body: input, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	preflight := response.Result.Preflight
	quote := preflight.Quote
	if preflight.Checks.Local == "" || preflight.Checks.External == "" ||
		quote.Route.ID <= 0 || quote.Amounts.Give == "" || quote.Amounts.Receive == "" || quote.Rate.Value == "" ||
		preflight.OperationContract.Version == "" || preflight.OperationContract.Route.ID != quote.Route.ID ||
		!validRouteSnapshot(preflight.Snapshot, quote.Route.ID) ||
		!validRouteSnapshot(preflight.OperationContract.Snapshot, quote.Route.ID) {
		return api.Response[PreflightResult]{}, &api.ProtocolError{
			Reason: "invalid preflight result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// Create creates an order with the caller's operation key. Use OrderRequest.JSON
// and CreateRaw when the integration must persist the exact request for recovery.
func (c *OrdersClient) Create(ctx context.Context, input OrderRequest, key string, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	return c.create(ctx, input, key, options)
}

// CreateRaw sends a previously prepared order as its original JSON bytes. Reuse
// the same bytes and operation key after a transport failure with an unknown outcome.
func (c *OrdersClient) CreateRaw(ctx context.Context, body json.RawMessage, key string, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return api.Response[OrderResult]{}, &api.RequestError{Reason: "order request body must be a JSON object"}
	}
	return c.create(ctx, body, key, options)
}

// create binds typed and preserved JSON inputs to the same order creation endpoint.
func (c *OrdersClient) create(ctx context.Context, body any, key string, options []api.RequestOptions) (api.Response[OrderResult], error) {
	resolved := api.ResolveOptions(options...)
	resolved.IdempotencyKey = key
	response, err := httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: ordersPath, Signed: true, Body: body, Options: resolved,
	})
	return validateOrderResult(response, err)
}

// Status reads the current status and complete order.
func (c *OrdersClient) Status(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderStatus], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[OrderStatus]{}, err
	}
	response, err := httpclient.Do[OrderStatus](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path + "/status", Signed: true, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	if !validOrderIdentity(response.Result.Order) || response.Result.Status.Key == "" {
		return api.Response[OrderStatus]{}, invalidOrderResult(response.Metadata)
	}
	return response, nil
}

// StatusSummary retrieves identifiers and status for a polling loop.
func (c *OrdersClient) StatusSummary(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderStatusSummary], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[OrderStatusSummary]{}, err
	}
	response, err := httpclient.Do[OrderStatusSummary](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path + "/status-summary", Signed: true, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	if response.Result.Order.PublicID == "" || response.Result.Status.Key == "" {
		return api.Response[OrderStatusSummary]{}, invalidOrderResult(response.Metadata)
	}
	return response, nil
}

// Actions reads the state transitions and verification requirements for an order.
func (c *OrdersClient) Actions(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderActionsResult], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[OrderActionsResult]{}, err
	}
	response, err := httpclient.Do[OrderActionsResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path + "/actions", Signed: true, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	actions := response.Result.Actions
	var status struct {
		Key string `json:"key"`
	}
	statusError := json.Unmarshal(actions.Status, &status)
	if statusError != nil || status.Key == "" || actions.AllowedActions == nil || actions.Transitions == nil {
		return api.Response[OrderActionsResult]{}, &api.ProtocolError{
			Reason: "invalid order actions result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// validateOrderStatuses preserves an empty dictionary while rejecting a
// missing array or entries without the database ID and stable status key.
// Localized names can legitimately be empty on an installation.
func validateOrderStatuses(response api.Response[OrderStatuses], err error) (api.Response[OrderStatuses], error) {
	if err != nil {
		return response, err
	}
	if response.Result.Statuses == nil {
		return api.Response[OrderStatuses]{}, &api.ProtocolError{
			Reason: "invalid order statuses result", Metadata: response.Metadata,
		}
	}
	for _, status := range response.Result.Statuses {
		if status.ID <= 0 || status.Key == "" {
			return api.Response[OrderStatuses]{}, &api.ProtocolError{
				Reason: "invalid order statuses result", Metadata: response.Metadata,
			}
		}
	}
	return response, nil
}

// Confirm reports the owner's payment declaration for an order. Use
// PaymentStatus to check whether the provider has confirmed payment.
func (c *OrdersClient) Confirm(ctx context.Context, order string, input ConfirmRequest, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[OrderResult]{}, err
	}
	response, err := httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: path + "/confirm",
		Signed: true, Body: input, Options: api.ResolveOptions(options...),
	})
	return validateOrderResult(response, err)
}

// Cancel requests an order cancellation through the action endpoint.
func (c *OrdersClient) Cancel(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[OrderResult]{}, err
	}
	response, err := httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: path + "/cancel", Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateOrderResult(response, err)
}

// CancelByDelete requests an order cancellation through the DELETE alias.
func (c *OrdersClient) CancelByDelete(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[OrderResult]{}, err
	}
	response, err := httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodDelete, Path: path, Signed: true, Options: api.ResolveOptions(options...),
	})
	return validateOrderResult(response, err)
}

// validateOrderResult prevents a malformed success envelope from masquerading
// as a completed order mutation. The identifier remains usable for recovery.
func validateOrderResult(response api.Response[OrderResult], err error) (api.Response[OrderResult], error) {
	if err != nil {
		return response, err
	}
	if !validOrderIdentity(response.Result.Order) {
		return api.Response[OrderResult]{}, invalidOrderResult(response.Metadata)
	}
	return response, nil
}

// validateOrderRead rejects a successful response without a stable order
// identity, which would make later polling or recovery ambiguous.
func validateOrderRead(response api.Response[Order], err error) (api.Response[Order], error) {
	if err != nil {
		return response, err
	}
	if !validOrderIdentity(response.Result) {
		return api.Response[Order]{}, invalidOrderResult(response.Metadata)
	}
	return response, nil
}

// validOrderIdentity checks the database and public identifiers guaranteed by
// the order resource. Historical orders receive a public ID fallback.
func validOrderIdentity(order Order) bool {
	return order.ID > 0 && order.PublicID != ""
}

// invalidOrderResult retains response metadata when an order result cannot be
// safely used for polling or write recovery.
func invalidOrderResult(metadata api.Metadata) error {
	return &api.ProtocolError{Reason: "invalid order result", Metadata: metadata}
}
