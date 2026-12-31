package exchanger

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Payments separates preparation of payment instructions, provider progress and
// receipt uploads. The customer declaration belongs to the order, while the
// provider reports its own confirmation.
//
// [Client.Payments] keeps the instruction request, progress checks and receipt
// uploads tied to one account. The session signs multipart receipt bytes as
// well as bodyless payment operations.
type Payments struct {
	nonBody
	session *session
}

// Instructions reads the current payment instructions for an order without
// creating a provider invoice.
//
// Check the status and mode before using the details. Only a ready order can
// expose requisites or a checkout URL. Treat both as private, and respect the
// returned expiry when displaying instructions.
func (service *Payments) Instructions(
	ctx context.Context,
	order string,
	options ...Options,
) (*Result[PaymentInstructions], error) {
	return perform[PaymentInstructions](
		ctx,
		service.session,
		operation.PaymentsInstructions,
		arguments{Path: map[string]string{"order": order}},
		checkPaymentInstructions,
		options,
	)
}

// Prepare asks the installation to prepare payment for an order using a
// bodyless request.
//
// The acknowledgement reports preparation state and deliberately omits the
// destination and checkout URL. Poll the instructions endpoint to obtain them.
// After an uncertain response, check the current state before requesting
// preparation again. Operator notification can be temporarily unavailable.
// Retry the same preparation request in that case.
func (service *Payments) Prepare(
	ctx context.Context,
	order string,
	options ...Options,
) (*Result[PaymentInstructions], error) {
	return perform[PaymentInstructions](
		ctx,
		service.session,
		operation.PaymentsPrepare,
		arguments{Path: map[string]string{"order": order}},
		checkPaymentPreparation,
		options,
	)
}

// Status reports whether the provider is checking or has confirmed payment for
// an order.
//
// The response includes up to 50 recorded transitions and a truncation
// indicator. Absence of a stored confirmation alone cannot prove that funds
// were never received. Reconcile the provider state before acting on an
// ambiguous result. The integration needs permission to read payment
// instructions for this order.
func (service *Payments) Status(
	ctx context.Context,
	order string,
	options ...Options,
) (*Result[ExchangeOrderPaymentStatus], error) {
	return perform[ExchangeOrderPaymentStatus](
		ctx,
		service.session,
		operation.PaymentsStatus,
		arguments{Path: map[string]string{"order": order}},
		checkExchangeOrderPaymentStatus,
		options,
	)
}

// Receipts lists the authenticated client's receipt metadata for an order in
// ascending ID order.
//
// Use NextAfterID from the preceding batch to continue. A missing continuation
// ends the scan. Results contain file identifiers, sizes and media types
// without downloading the evidence itself. Pass the continuation in
// ReceiptQuery.AfterID and leave it zero for the first call.
func (service *Payments) Receipts(
	ctx context.Context,
	order string,
	query ReceiptQuery,
	options ...Options,
) (*Result[ExchangeOrderReceipts], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	batch, err := perform[ExchangeOrderReceipts](
		ctx,
		service.session,
		operation.PaymentsReceipts,
		arguments{
			Path:  map[string]string{"order": order},
			Query: values,
		},
		checkExchangeOrderReceipts,
		options,
	)
	if err != nil {
		return nil, err
	}
	if !query.accepts(batch.Data) {
		return nil, decodingError(batch.Meta, "invalid receipt continuation")
	}
	return batch, nil
}

// AttachReceipt attaches one receipt file to an owned order and returns the
// stored receipt metadata.
//
// Retain the order reference, key and original file bytes together. A replay
// with the same key and file can recover the receipt after the response cache
// expires. If the receipt disappears or changes owner, a 404 leaves the key
// occupied. Uploading evidence never confirms payment. Supply key directly and
// leave Options.IdempotencyKey empty.
func (service *Payments) AttachReceipt(
	ctx context.Context,
	order string,
	file Upload,
	key string,
	options ...Options,
) (*Result[ReceiptResult], error) {
	return perform[ReceiptResult](
		ctx,
		service.session,
		operation.PaymentsAttachReceipt,
		arguments{
			Path:   map[string]string{"order": order},
			Upload: &file,
			Key:    key,
		},
		checkReceiptResult,
		options,
	)
}
