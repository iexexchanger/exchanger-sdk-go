package exchanger

import (
	"context"
	"iter"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// History provides order searches, status dictionaries and point lookups for
// imports. The public dictionary is available before sign-in. Order records are
// always scoped to the authenticated client.
//
// [Client.History] keeps the status vocabulary and order searches on the same
// installation. Each traversal owns its own position so independent imports can
// share the client.
type History struct {
	nonBody
	session *session
}

// PublicStatuses loads the public order status dictionary without
// authenticating a client.
//
// Use the stable keys to build a filter and the translated names for display.
// The dictionary contains no private order data and does not grant permission
// to perform an action on an order.
func (service *History) PublicStatuses(ctx context.Context, options ...Options) (*Result[StatusList], error) {
	return perform[StatusList](
		ctx,
		service.session,
		operation.HistoryPublicStatuses,
		arguments{},
		checkStatusList,
		options,
	)
}

// Statuses retrieves the status dictionary through the authenticated order
// history endpoint.
//
// Use the published IDs and keys when building order filters. Sort and
// presentation fields describe the dictionary. To learn what a customer can do
// with one order, read that order's allowed actions. The token needs status
// dictionary or order history access.
func (service *History) Statuses(ctx context.Context, options ...Options) (*Result[StatusList], error) {
	return perform[StatusList](
		ctx,
		service.session,
		operation.HistoryStatuses,
		arguments{},
		checkStatusList,
		options,
	)
}

// List returns a single page of the current client's orders matching the
// supplied filters.
//
// Select status keys or a numeric status ID and preserve decimal amount bounds
// as text. Use pagination metadata to distinguish an empty page from the end of
// a larger import. The query never changes order state. Use [History.Pages] for
// an import that spans several responses.
func (service *History) List(ctx context.Context, query OrderQuery, options ...Options) (*Result[[]Order], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[[]Order](
		ctx,
		service.session,
		operation.HistoryList,
		arguments{Query: values},
		checkOrderPage,
		options,
	)
}

// Pages iterates through a bounded number of order pages without prefetching.
//
// Set a positive maxPages value. Commit each page before recording its
// continuation. Resume with the same filters, sort and page size. The iterator
// stops on cancellation or an inconsistent position and leaves previously
// processed pages intact. Check the error yielded by the iterator before
// accessing page.Data or page.Meta.
func (service *History) Pages(
	ctx context.Context,
	query OrderQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[[]Order], error] {
	values, err := query.values()
	return pages[[]Order](
		ctx,
		service.session,
		operation.HistoryList,
		values,
		err,
		maxPages,
		checkOrderPage,
		options,
	)
}

// Get retrieves one order from the authenticated history using an ID, public
// number or tracking reference.
//
// Use this lookup to reconcile an imported row with the latest server record.
// If the account cannot access the order, no substitute row is returned. Keep
// customer details out of import logs.
func (service *History) Get(ctx context.Context, order string, options ...Options) (*Result[Order], error) {
	return perform[Order](
		ctx,
		service.session,
		operation.HistoryGet,
		arguments{Path: map[string]string{"order": order}},
		checkOrder,
		options,
	)
}
