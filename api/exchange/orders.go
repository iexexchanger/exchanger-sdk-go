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
	return httpclient.Do[OrderStatuses](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: "/public/orders/statuses", Options: api.ResolveOptions(options...),
	})
}

// Statuses reads the status dictionary through the signed account endpoint.
func (c *OrdersClient) Statuses(ctx context.Context, options ...api.RequestOptions) (api.Response[OrderStatuses], error) {
	return httpclient.Do[OrderStatuses](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: ownedOrdersPath + "/statuses", Signed: true, Options: api.ResolveOptions(options...),
	})
}

// List retrieves the account's orders with the selected filter, sort and pagination fields.
func (c *OrdersClient) List(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Order], error) {
	return httpclient.Do[[]Order](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: ownedOrdersPath, Signed: true, Query: query, Options: api.ResolveOptions(options...),
	})
}

// Owned reads one order through the account order endpoint.
func (c *OrdersClient) Owned(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[Order], error) {
	return httpclient.Do[Order](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ownedOrdersPath, order), Signed: true, Options: api.ResolveOptions(options...),
	})
}

// Get reads an order by database ID, public ID or tracking ID.
func (c *OrdersClient) Get(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[Order], error) {
	return httpclient.Do[Order](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ordersPath, order), Signed: true, Options: api.ResolveOptions(options...),
	})
}

// Preflight validates the supplied order fields and snapshot without creating the order.
func (c *OrdersClient) Preflight(ctx context.Context, input OrderRequest, options ...api.RequestOptions) (api.Response[PreflightResult], error) {
	return httpclient.Do[PreflightResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: ordersPath + "/preflight", Signed: true, Body: input, Options: api.ResolveOptions(options...),
	})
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
	return httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: ordersPath, Signed: true, Body: body, Options: resolved,
	})
}

// Status reads the current status and complete order.
func (c *OrdersClient) Status(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderStatus], error) {
	return httpclient.Do[OrderStatus](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ordersPath, order) + "/status", Signed: true, Options: api.ResolveOptions(options...),
	})
}

// StatusSummary retrieves identifiers and status for a polling loop.
func (c *OrdersClient) StatusSummary(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderStatusSummary], error) {
	return httpclient.Do[OrderStatusSummary](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ordersPath, order) + "/status-summary", Signed: true, Options: api.ResolveOptions(options...),
	})
}

// Actions reads the state transitions and verification requirements for an order.
func (c *OrdersClient) Actions(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderActionsResult], error) {
	return httpclient.Do[OrderActionsResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ordersPath, order) + "/actions", Signed: true, Options: api.ResolveOptions(options...),
	})
}

// Confirm reports the owner's payment declaration for an order. Use
// PaymentStatus to check whether the provider has confirmed payment.
func (c *OrdersClient) Confirm(ctx context.Context, order string, input ConfirmRequest, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	return httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: orderPath(ordersPath, order) + "/confirm",
		Signed: true, Body: input, Options: api.ResolveOptions(options...),
	})
}

// Cancel requests an order cancellation through the action endpoint.
func (c *OrdersClient) Cancel(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	return httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: orderPath(ordersPath, order) + "/cancel", Signed: true, Options: api.ResolveOptions(options...),
	})
}

// CancelByDelete requests an order cancellation through the DELETE alias.
func (c *OrdersClient) CancelByDelete(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderResult], error) {
	return httpclient.Do[OrderResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodDelete, Path: orderPath(ordersPath, order), Signed: true, Options: api.ResolveOptions(options...),
	})
}
