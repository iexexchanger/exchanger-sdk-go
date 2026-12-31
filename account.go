package exchanger

import (
	"context"
	"iter"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Account reads the signed-in client profile and manages order reviews. The
// profile covers this account's token grants, while review searches contain
// only published entries.
//
// [Client.Account] associates reviews and profile reads with the authenticated
// customer. Review ownership is checked by the installation when a submission
// arrives.
type Account struct {
	nonBody
	session *session
}

// Profile reads the current account and the permissions of the token used for
// this request.
//
// Use the profile to check account identity and effective scopes before
// starting an operation. The result can contain contact details and token
// metadata. Keep it out of public logs and shared caches. The token needs
// permission to read the current client profile.
func (service *Account) Profile(ctx context.Context, options ...Options) (*Result[AccountProfile], error) {
	return perform[AccountProfile](
		ctx,
		service.session,
		operation.AccountProfile,
		arguments{},
		checkAccountProfile,
		options,
	)
}

// Reviews returns one page of published customer reviews matching the order,
// rating or date filters.
//
// Check publication state when comparing the list with a recent submission. A
// review still awaiting moderation can be absent even if creation succeeded.
// Request another page only when the metadata indicates more results. The
// server can reject invalid review filters.
func (service *Account) Reviews(
	ctx context.Context,
	query ReviewQuery,
	options ...Options,
) (*Result[[]Review], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[[]Review](
		ctx,
		service.session,
		operation.AccountReviews,
		arguments{Query: values},
		checkReviewPage,
		options,
	)
}

// ReviewPages iterates over published reviews in bounded batches while
// preserving the initial search criteria.
//
// Use a positive maxPages value for an import and stop early when the target
// review is found. Each page is fetched only on demand. An invalid continuation
// ends the scan without silently skipping reviews.
func (service *Account) ReviewPages(
	ctx context.Context,
	query ReviewQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[[]Review], error] {
	values, err := query.values()
	return pages[[]Review](
		ctx,
		service.session,
		operation.AccountReviews,
		values,
		err,
		maxPages,
		checkReviewPage,
		options,
	)
}

// Review submits a customer review for one of the current client's orders.
//
// Provide the author's name and text with exactly one order or tracking
// reference. Optional scores range from one to five. Inspect the returned
// moderation status before displaying the review. A missing public listing
// alone is no reason to post it twice. Zero omits an optional score in
// ReviewInput.
func (service *Account) Review(
	ctx context.Context,
	input ReviewInput,
	options ...Options,
) (*Result[ReviewResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[ReviewResult](
		ctx,
		service.session,
		operation.AccountReview,
		arguments{JSON: body},
		checkReviewResult,
		options,
	)
}
