package exchanger

import (
	"context"
	"iter"
	"strconv"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Catalog connects payment systems to concrete exchange routes. Use route
// details for operation terms and capabilities for the fields, uploads and
// actions available to the customer.
//
// [Client.Catalog] uses the client's installation and locale for both catalog
// discovery and route-specific form definitions. No catalog page or snapshot is
// cached by this resource.
type Catalog struct {
	nonBody
	session *session
}

// PaymentSystems reads one page of active payment systems for the selected
// side, currency or network.
//
// A system describes one side of an exchange. Use its identifiers and supported
// connections to narrow route discovery. Pagination metadata describes this
// page even when no systems match. The installation can reject unsupported side
// or currency filters.
func (service *Catalog) PaymentSystems(
	ctx context.Context,
	query PaymentSystemQuery,
	options ...Options,
) (*Result[[]PaymentSystem], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[[]PaymentSystem](
		ctx,
		service.session,
		operation.CatalogPaymentSystems,
		arguments{Query: values},
		checkPaymentSystemPage,
		options,
	)
}

// PaymentSystemPages walks matching payment systems on demand, yielding one
// response per catalog page.
//
// Set a positive maxPages value and keep the currency and network filters
// stable when resuming. Breaking the loop prevents another request. A malformed
// continuation ends the traversal with an error. The iterator yields a terminal
// error if ctx is cancelled between pages.
func (service *Catalog) PaymentSystemPages(
	ctx context.Context,
	query PaymentSystemQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[[]PaymentSystem], error] {
	values, err := query.values()
	return pages[[]PaymentSystem](
		ctx,
		service.session,
		operation.CatalogPaymentSystems,
		values,
		err,
		maxPages,
		checkPaymentSystemPage,
		options,
	)
}

// Routes lists one page of exchange directions matching the selected source and
// destination.
//
// Inspect each route's enabled flag and use its ID for pricing. Display names
// may be absent. An empty result means the current filters yielded no routes on
// this page. The server can reject an invalid route filter or sort.
func (service *Catalog) Routes(
	ctx context.Context,
	query RouteQuery,
	options ...Options,
) (*Result[[]ExchangeRoute], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[[]ExchangeRoute](
		ctx,
		service.session,
		operation.CatalogRoutes,
		arguments{Query: values},
		checkExchangeRoutePage,
		options,
	)
}

// RoutePages streams successive pages of exchange directions for a fixed
// selection.
//
// Only advancing the iterator requests another page, up to the positive page
// budget. Stop when a matching enabled direction is found. Invalid or repeated
// positions fail the traversal before more rows are exposed.
func (service *Catalog) RoutePages(
	ctx context.Context,
	query RouteQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[[]ExchangeRoute], error] {
	values, err := query.values()
	return pages[[]ExchangeRoute](
		ctx,
		service.session,
		operation.CatalogRoutes,
		values,
		err,
		maxPages,
		checkExchangeRoutePage,
		options,
	)
}

// Route reads the catalog entry for one active route ID.
//
// Use the returned currencies, limits and rate information for the route
// picker. If the installation no longer exposes this ID, refresh the route list
// before requesting a price. A disabled direction may disappear from the active
// catalog.
func (service *Catalog) Route(
	ctx context.Context,
	routeID int64,
	options ...Options,
) (*Result[ExchangeRoute], error) {
	return perform[ExchangeRoute](
		ctx,
		service.session,
		operation.CatalogRoute,
		arguments{
			Path: map[string]string{"route": strconv.FormatInt(routeID, 10)},
		},
		checkExchangeRouteFor(routeID),
		options,
	)
}

// Resolve returns the operation contract for a route ID or a currency pair.
// Read Data.Contract for form and fee rules, Data.Route for pricing choices
// and Data.Snapshot for the terms the customer reviewed. Refresh the contract
// when either currency changes. An incomplete pair fails before transmission.
func (service *Catalog) Resolve(
	ctx context.Context,
	query Selector,
	options ...Options,
) (*Result[OperationContract], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[OperationContract](
		ctx,
		service.session,
		operation.CatalogResolve,
		arguments{Query: values},
		checkOperationContractFor(query.RouteID),
		options,
	)
}

// Capabilities reads the available actions, field definitions and upload
// rules for a route ID or a currency pair. The same [Selector] works with
// [Catalog.Resolve]. Use Data.Capabilities.RouteID to identify the direction
// returned for a currency pair.
//
// Evaluate conditional requirements using answers from the same field group.
// Fields can share keys across groups. Refresh the matrix when the form
// revision changes and run preflight again before submission. Use
// [ExchangeDynamicField.IsRequired] with only the answers for the field being
// evaluated and its siblings.
func (service *Catalog) Capabilities(
	ctx context.Context,
	query Selector,
	options ...Options,
) (*Result[CapabilityReport], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[CapabilityReport](
		ctx,
		service.session,
		operation.CatalogCapabilities,
		arguments{Query: values},
		checkCapabilityReportFor(query.RouteID),
		options,
	)
}
