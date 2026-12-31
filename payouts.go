package exchanger

import (
	"context"
	"encoding/json"
	"iter"
	"strconv"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Payouts previews partner withdrawals, submits payout requests and reads their
// processing state. An accepted request can debit the available balance while
// confirmation or transfer remains pending.
//
// [Client.Payouts] binds balance checks and withdrawal requests to one partner
// account. The client leaves the operation key and the saved payout payload
// under caller control.
type Payouts struct {
	nonBody
	session *session
}

// Methods lists the currencies and withdrawal methods available to this
// partner, together with the base balance.
//
// Check the minimum, request eligibility, wallet restrictions, precision and
// confirmation policy before asking for an amount. A listed method can still
// become unavailable by the time the customer confirms. The token must be
// permitted to read partner withdrawal options.
func (service *Payouts) Methods(ctx context.Context, options ...Options) (*Result[PayoutOptions], error) {
	return perform[PayoutOptions](
		ctx,
		service.session,
		operation.PayoutsMethods,
		arguments{},
		checkPayoutOptions,
		options,
	)
}

// List reads one page of partner payout requests filtered by status, currency,
// amount or date.
//
// Keep the requested amount distinct from the debit in the base currency. Check
// individual payout states before treating an accepted withdrawal as paid. The
// result may contain private destination details. Unsupported payout filters
// can prevent a history lookup.
func (service *Payouts) List(
	ctx context.Context,
	query PayoutQuery,
	options ...Options,
) (*Result[[]PartnerPayout], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[[]PartnerPayout](
		ctx,
		service.session,
		operation.PayoutsList,
		arguments{Query: values},
		checkPartnerPayoutPage,
		options,
	)
}

// Pages walks withdrawal history lazily up to a positive page budget.
//
// Persist each payout ID and its latest status before checkpointing the page.
// Breaking iteration prevents further reads. If a response contains an
// inconsistent position, resume from the last confirmed checkpoint with
// unchanged filters.
func (service *Payouts) Pages(
	ctx context.Context,
	query PayoutQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[[]PartnerPayout], error] {
	values, err := query.values()
	return pages[[]PartnerPayout](
		ctx,
		service.session,
		operation.PayoutsList,
		values,
		err,
		maxPages,
		checkPartnerPayoutPage,
		options,
	)
}

// Get retrieves an owned payout request by ID, including its confirmation
// policy.
//
// Use the status and available processing timestamps to distinguish a pending
// request from a completed transfer. A lookup failure does not establish that a
// previous debit failed. Resolve the original request before considering a new
// one. The payout ID must identify a request owned by this partner.
func (service *Payouts) Get(ctx context.Context, payoutID int64, options ...Options) (*Result[PayoutDetail], error) {
	return perform[PayoutDetail](
		ctx,
		service.session,
		operation.PayoutsGet,
		arguments{
			Path: map[string]string{
				"payout": strconv.FormatInt(payoutID, 10),
			},
		},
		withResourceID(checkPayoutDetail, payoutID, "payout"),
		options,
	)
}

// Request creates a pending withdrawal and debits the requested base amount
// from the available partner balance once.
//
// Omitting the amount requests the entire available balance. Persist the body
// and key before sending. Reusing both returns the existing request even after
// the response cache expires. Inspect the confirmation requirement because
// email approval and transfer processing may still be pending. Pass a nil
// Amount only for an intentional full withdrawal. Recover saved payloads with
// [Payouts.RequestJSON].
func (service *Payouts) Request(
	ctx context.Context,
	input PayoutInput,
	key string,
	options ...Options,
) (*Result[PayoutReceipt], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[PayoutReceipt](
		ctx,
		service.session,
		operation.PayoutsRequest,
		arguments{JSON: body, Key: key},
		checkPayoutReceiptFor(input.CurrencyID),
		options,
	)
}

// RequestJSON sends a previously serialized withdrawal with the original
// idempotency key.
//
// Use the unchanged bytes from [PayoutInput.JSON] to recover an uncertain
// debit. The SDK validates the payload and signs a new HTTP attempt. Check the
// payout ID, replay indicator and confirmation requirement before updating the
// local ledger. Only currency_id, wallet and amount are accepted in the
// saved object. An omitted or null amount requests the entire base balance.
func (service *Payouts) RequestJSON(
	ctx context.Context,
	body json.RawMessage,
	key string,
	options ...Options,
) (*Result[PayoutReceipt], error) {
	currencyID, err := verifyPayoutReplay(body, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[PayoutReceipt](
		ctx,
		service.session,
		operation.PayoutsRequest,
		arguments{JSON: body, Key: key},
		checkPayoutReceiptFor(currencyID),
		options,
	)
}

// Preview calculates the requested payout, base amount and fees at current
// conditions.
//
// Choose an available currency and wallet. Leaving the amount absent previews
// the full balance. The result includes precision and confirmation
// requirements. A preview creates no withdrawal, reserves no funds and does not
// lock the quoted terms. Read Data.Preview.Amount.Base alongside the displayed
// payout currency.
func (service *Payouts) Preview(
	ctx context.Context,
	input PayoutInput,
	options ...Options,
) (*Result[PreviewResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[PreviewResult](
		ctx,
		service.session,
		operation.PayoutsPreview,
		arguments{JSON: body},
		withResourceID(checkPreviewResult, input.CurrencyID, "preview", "currency"),
		options,
	)
}
