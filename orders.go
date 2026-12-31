package exchanger

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Orders tracks individual exchanges and issues customer actions. An order can
// be located by database ID, public number or tracking reference. Permission to
// act depends on its current state.
//
// [Client.Orders] connects order lookups and transitions to the same
// authenticated account. Action availability is evaluated by the server for
// each order and can change between calls.
type Orders struct {
	nonBody
	session *session
}

// Find retrieves the authenticated client's order by ID, public number or
// tracking reference.
//
// Use the order's exact amounts and state to render its details. The record may
// include payment data and customer contact information. Prefer the compact
// summary when polling needs only the current state.
func (service *Orders) Find(ctx context.Context, order string, options ...Options) (*Result[Order], error) {
	return perform[Order](
		ctx,
		service.session,
		operation.OrdersFind,
		arguments{Path: map[string]string{"order": order}},
		checkOrder,
		options,
	)
}

// CancelByDelete requests cancellation of the identified exchange using the
// HTTP DELETE operation.
//
// The result describes the order after the cancellation request. Its history
// remains relevant. Check the current actions before attempting a transition.
// If the response is lost, read the order before sending another cancellation.
// Use [Orders.Cancel] for the corresponding POST action.
func (service *Orders) CancelByDelete(
	ctx context.Context,
	order string,
	options ...Options,
) (*Result[OrderReceipt], error) {
	return perform[OrderReceipt](
		ctx,
		service.session,
		operation.OrdersCancelByDelete,
		arguments{Path: map[string]string{"order": order}},
		checkOrderReceipt,
		options,
	)
}

// Status reads the order and its current status together for a supplied order
// reference.
//
// Use the returned status key and finality flag to decide whether to continue
// polling. A customer declaration and a provider confirmation are distinct
// signals. Read payment progress when a settlement decision matters. Use
// [Orders.Summary] to avoid fetching the full order on each poll.
func (service *Orders) Status(ctx context.Context, order string, options ...Options) (*Result[OrderStatus], error) {
	return perform[OrderStatus](
		ctx,
		service.session,
		operation.OrdersStatus,
		arguments{Path: map[string]string{"order": order}},
		checkOrderStatus,
		options,
	)
}

// Actions inspects the current transitions and requirements for an order
// without applying them.
//
// Use the allowed actions to enable confirmation or cancellation controls. The
// order can advance between this read and a write. Refresh the action list if
// the server rejects a transition that was previously available. The server can
// deny access to the requested order's transition rules.
func (service *Orders) Actions(ctx context.Context, order string, options ...Options) (*Result[ActionReport], error) {
	return perform[ActionReport](
		ctx,
		service.session,
		operation.OrdersActions,
		arguments{Path: map[string]string{"order": order}},
		checkActionReport,
		options,
	)
}

// Confirm records the customer's paid or unpaid declaration for the identified
// order.
//
// Choose exactly "paid" or "unpaid" and inspect the returned order state. A
// customer declaration does not establish provider settlement. After an
// uncertain response, read the order and payment progress before declaring
// again. Set ConfirmInput.Type explicitly. The zero value is invalid.
func (service *Orders) Confirm(
	ctx context.Context,
	order string,
	input ConfirmInput,
	options ...Options,
) (*Result[OrderReceipt], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[OrderReceipt](
		ctx,
		service.session,
		operation.OrdersConfirm,
		arguments{
			Path: map[string]string{"order": order},
			JSON: body,
		},
		checkOrderReceipt,
		options,
	)
}

// Cancel requests cancellation through the order's POST action and returns the
// resulting order.
//
// Cancellation is subject to the current state. If another actor advanced the
// order or the request timed out, inspect the latest state and permitted
// actions before trying again.
func (service *Orders) Cancel(ctx context.Context, order string, options ...Options) (*Result[OrderReceipt], error) {
	return perform[OrderReceipt](
		ctx,
		service.session,
		operation.OrdersCancel,
		arguments{Path: map[string]string{"order": order}},
		checkOrderReceipt,
		options,
	)
}

// Summary reads the order references, current status and last update time for
// lightweight polling.
//
// Use the stable status key for decisions and the localized name for display.
// Stop polling when the status is final. Fetch the full record separately when
// amounts or customer information are needed.
func (service *Orders) Summary(
	ctx context.Context,
	order string,
	options ...Options,
) (*Result[ExchangeOrderStatusSummary], error) {
	return perform[ExchangeOrderStatusSummary](
		ctx,
		service.session,
		operation.OrdersSummary,
		arguments{Path: map[string]string{"order": order}},
		checkExchangeOrderStatusSummary,
		options,
	)
}
