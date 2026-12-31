package exchanger

import (
	"cmp"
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

// Resolve looks up operation details using a route ID or a complete source and
// destination pair.
//
// Use a selector when the customer supplied currency codes or identifiers
// instead of a route number. Read the resolved route ID from the response
// before requesting its capabilities. An incomplete pair cannot identify a
// direction.
func (service *Catalog) Resolve(
	ctx context.Context,
	query Selector,
	options ...Options,
) (*Result[ExchangeRouteDetail], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[ExchangeRouteDetail](
		ctx,
		service.session,
		operation.CatalogResolve,
		arguments{Query: values},
		checkExchangeRouteDetailFor(cmp.Or(query.RouteID, query.DirectionID)),
		options,
	)
}

// Details retrieves the operation contract and route details for a known
// direction ID.
//
// Use the published pricing choices and form definitions when constructing a
// draft. Preserve any returned snapshot with the direction it describes.
// Refresh stale terms before asking the customer to confirm them. The requested
// route must still expose an active operation contract.
func (service *Catalog) Details(
	ctx context.Context,
	routeID int64,
	options ...Options,
) (*Result[ExchangeRouteDetail], error) {
	return perform[ExchangeRouteDetail](
		ctx,
		service.session,
		operation.CatalogDetails,
		arguments{
			Path: map[string]string{"route": strconv.FormatInt(routeID, 10)},
		},
		checkExchangeRouteDetailFor(routeID),
		options,
	)
}

// Capabilities reads the available actions, field definitions and upload rules
// for a route ID.
//
// Evaluate conditional requirements using answers from the same field group.
// Fields can share keys across groups. Refresh the matrix when the form
// revision changes and run preflight again before submission. Use
// [ExchangeDynamicField.IsRequired] with only the answers for the field being
// evaluated and its siblings.
func (service *Catalog) Capabilities(
	ctx context.Context,
	routeID int64,
	options ...Options,
) (*Result[CapabilityReport], error) {
	return perform[CapabilityReport](
		ctx,
		service.session,
		operation.CatalogCapabilities,
		arguments{
			Path: map[string]string{"route": strconv.FormatInt(routeID, 10)},
		},
		checkCapabilityReportFor(routeID),
		options,
	)
}

// PairDetails reads route details by the numeric IDs of the give and receive
// currencies.
//
// The order of the identifiers determines the direction. Use the route and
// contract returned for this pair rather than applying the reverse direction's
// rates or limits. A missing pair requires a new catalog selection. Pass the
// source as fromID and the destination as toID.
func (service *Catalog) PairDetails(
	ctx context.Context,
	fromID int64,
	toID int64,
	options ...Options,
) (*Result[ExchangeRouteDetail], error) {
	return perform[ExchangeRouteDetail](
		ctx,
		service.session,
		operation.CatalogPairDetails,
		arguments{
			Path: map[string]string{
				"from": strconv.FormatInt(fromID, 10),
				"to":   strconv.FormatInt(toID, 10),
			},
		},
		checkExchangeRouteDetail,
		options,
	)
}

// PairCapabilities resolves the operation matrix for an ordered pair of
// currency IDs.
//
// Use the returned route ID and field groups together when preparing a form.
// Check file restrictions and available actions again if the customer changes
// either side. Unsupported pairs can fail even when both currencies are listed.
// Read Data.Capabilities.DynamicFields for the resolved direction.
func (service *Catalog) PairCapabilities(
	ctx context.Context,
	fromID int64,
	toID int64,
	options ...Options,
) (*Result[CapabilityReport], error) {
	return perform[CapabilityReport](
		ctx,
		service.session,
		operation.CatalogPairCapabilities,
		arguments{
			Path: map[string]string{
				"from": strconv.FormatInt(fromID, 10),
				"to":   strconv.FormatInt(toID, 10),
			},
		},
		checkCapabilityReport,
		options,
	)
}
