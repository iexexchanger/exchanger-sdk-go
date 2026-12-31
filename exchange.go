package exchanger

import (
	"context"
	"encoding/json"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Exchange prices and checks order drafts before creating an exchange. Carry
// exact decimal inputs and the corresponding signed snapshot from one stage to
// the next. Only submission creates an order.
//
// [Client.Exchange] uses one account and origin for quote, preflight and
// submission. The caller owns the draft, its snapshot and the durable key used
// to recover an uncertain write.
type Exchange struct {
	nonBody
	session *session
}

// Quote calculates the give and receive amounts for one route and a positive
// decimal amount.
//
// Keep the rate, amounts and snapshot from the same result. A quote creates no
// order and reserves no funds. When the route, price options or amount change,
// obtain a new quote before preflight to avoid using a stale snapshot. Copy
// Data.Snapshot into the order draft while retaining the same QuoteInput.
func (service *Exchange) Quote(
	ctx context.Context,
	input QuoteInput,
	options ...Options,
) (*Result[QuoteResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[QuoteResult](
		ctx,
		service.session,
		operation.ExchangeQuote,
		arguments{JSON: body},
		withResourceID(checkQuoteResult, input.RouteID, "quote", "route"),
		options,
	)
}

// Simulate runs the sandbox order workflow with the supplied draft and returns
// the simulation and preflight result.
//
// This operation creates no exchange order. Inspect the simulation and event
// identifiers separately from the eligibility flags. For a selected city with
// handover enabled, supply the required office or courier details. A token
// without sandbox access can be rejected even when it can quote the same route.
// Invalid handover selections can produce HTTP 422 before a simulation is
// returned.
func (service *Exchange) Simulate(
	ctx context.Context,
	input OrderInput,
	options ...Options,
) (*Result[SimulationResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[SimulationResult](
		ctx,
		service.session,
		operation.ExchangeSimulate,
		arguments{JSON: body},
		withResourceID(checkSimulationResult, input.RouteID, "simulation", "preflight", "quote", "route"),
		options,
	)
}

// Preflight checks a proposed exchange against the current route, account and
// submitted field values.
//
// A successful response can still identify missing fields. External checks are
// deferred until creation. Inspect both eligibility flags and validation
// issues. Keep the reviewed inputs with the returned snapshot and repeat the
// check after edits. No order is created. Inspect Data.Preflight.CanCreateOrder
// even when err is nil.
func (service *Exchange) Preflight(
	ctx context.Context,
	input OrderInput,
	options ...Options,
) (*Result[PreflightResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[PreflightResult](
		ctx,
		service.session,
		operation.ExchangePreflight,
		arguments{JSON: body},
		withResourceID(checkPreflightResult, input.RouteID, "preflight", "quote", "route"),
		options,
	)
}

// Submit creates an exchange order from the reviewed draft and returns the
// resulting order record.
//
// Persist the exact JSON and a new operation key before the first attempt. A
// timeout can occur after creation. Reconcile against order history or resubmit
// the same bytes and key. Changing the key can create another order. Use
// [Exchange.SubmitJSON] when the original request is already serialized.
func (service *Exchange) Submit(
	ctx context.Context,
	input OrderInput,
	key string,
	options ...Options,
) (*Result[OrderReceipt], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[OrderReceipt](
		ctx,
		service.session,
		operation.ExchangeSubmit,
		arguments{JSON: body, Key: key},
		checkOrderReceipt,
		options,
	)
}

// SubmitJSON submits the original JSON bytes of a saved order with the key
// assigned before the first attempt.
//
// Pass the bytes produced by [OrderInput.JSON], including any original
// whitespace. Only exact top-level [OrderInput] field names are accepted.
// Nested form keys and snapshot extensions retain their original spelling.
// The SDK signs each attempt separately without re-encoding the document.
// Inspect the returned order and replay metadata before applying local effects.
func (service *Exchange) SubmitJSON(
	ctx context.Context,
	body json.RawMessage,
	key string,
	options ...Options,
) (*Result[OrderReceipt], error) {
	if err := verifyOrderReplay(body, service.session.config.MaxRequestBytes); err != nil {
		return nil, err
	}
	return perform[OrderReceipt](
		ctx,
		service.session,
		operation.ExchangeSubmit,
		arguments{JSON: body, Key: key},
		checkOrderReceipt,
		options,
	)
}
