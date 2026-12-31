package exchanger

import (
	"context"
	"iter"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Partners connects referral activity, exchange bonuses and the partner
// balance. Compare ledger totals and reversals with the detailed rows before
// reconciling earnings or requesting a withdrawal.
//
// [Client.Partners] keeps partner reports scoped to the account whose
// integration credentials are active. Each report uses its own permission and
// query filters.
type Partners struct {
	nonBody
	session *session
}

// Profile reads the partner's program terms, referral link, balance and
// activity summary.
//
// Use the referral code supplied by the installation and handle an absent
// program or link. The current percentages describe this account's terms.
// Historical bonus amounts belong to their individual exchange records. The
// authenticated account needs access to its partner profile.
func (service *Partners) Profile(ctx context.Context, options ...Options) (*Result[PartnerOverview], error) {
	return perform[PartnerOverview](
		ctx,
		service.session,
		operation.PartnersProfile,
		arguments{},
		checkPartnerOverview,
		options,
	)
}

// Statistics returns the partner balance with referral, exchange, payout and
// ledger aggregates.
//
// Keep available and held funds separate. Use the per-currency breakdown for
// monetary comparisons, especially when an aggregate has no single currency.
// These figures can change before a payout request is submitted. Partner
// reporting requires a statistics grant separate from ordinary profile access.
func (service *Partners) Statistics(ctx context.Context, options ...Options) (*Result[PartnerReport], error) {
	return perform[PartnerReport](
		ctx,
		service.session,
		operation.PartnersStatistics,
		arguments{},
		checkPartnerReport,
		options,
	)
}

// Referrals lists a page of referred customers and their order activity.
//
// Filter by the referral or client details when reconciling a known
// registration. A row may remain after client information is unavailable. Use
// the referral ID to track that row and keep contact details private.
func (service *Partners) Referrals(
	ctx context.Context,
	query ReferralQuery,
	options ...Options,
) (*Result[[]PartnerReferral], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[[]PartnerReferral](
		ctx,
		service.session,
		operation.PartnersReferrals,
		arguments{Query: values},
		checkPartnerReferralPage,
		options,
	)
}

// ReferralPages reads successive pages of matching referrals with a
// caller-defined request budget.
//
// Store the referral rows before advancing the import checkpoint. A positive
// page limit bounds each run. On a failed page, restart from the last committed
// position and preserve the original customer filters.
func (service *Partners) ReferralPages(
	ctx context.Context,
	query ReferralQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[[]PartnerReferral], error] {
	values, err := query.values()
	return pages[[]PartnerReferral](
		ctx,
		service.session,
		operation.PartnersReferrals,
		values,
		err,
		maxPages,
		checkPartnerReferralPage,
		options,
	)
}

// Exchanges reads one page of exchange bonuses and reversals credited to the
// current partner.
//
// Filter by client, order, status or bonus range. Use the reversal reference to
// reconcile an adjustment with its original entry and retain the currency of
// each amount when aggregating results. Invalid bonus ranges can prevent the
// report from being generated.
func (service *Partners) Exchanges(
	ctx context.Context,
	query PartnerExchangeQuery,
	options ...Options,
) (*Result[[]PartnerExchange], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[[]PartnerExchange](
		ctx,
		service.session,
		operation.PartnersExchanges,
		arguments{Query: values},
		checkPartnerExchangePage,
		options,
	)
}

// ExchangePages traverses partner exchange entries while retaining the selected
// bonus and order filters.
//
// Assign a positive maxPages value and reconcile by entry ID, since one
// exchange can be associated with a reversal. Stop on a failed page and keep
// the last committed continuation for a later run. A cancelled ctx terminates
// traversal even when the page budget has not been reached.
func (service *Partners) ExchangePages(
	ctx context.Context,
	query PartnerExchangeQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[[]PartnerExchange], error] {
	values, err := query.values()
	return pages[[]PartnerExchange](
		ctx,
		service.session,
		operation.PartnersExchanges,
		values,
		err,
		maxPages,
		checkPartnerExchangePage,
		options,
	)
}
