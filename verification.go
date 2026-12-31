package exchanger

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Verification discovers identity and card checks and submits the evidence
// requested by the installation. Check which actions are allowed before
// resubmitting a rejected verification.
//
// [Client.Verification] binds forms and verification records to the same
// account as its uploaded evidence. The session never stores form answers
// between requests.
type Verification struct {
	nonBody
	session *session
}

// ForOrder reads the identity and card checks currently applicable to a
// specific order.
//
// Inspect the current verification states, submission permissions and payment
// restrictions separately. A required check may already be under review.
// Refresh this view before requesting additional evidence from the customer.
// Read the identity and card branches of Data.Requirements independently.
func (service *Verification) ForOrder(
	ctx context.Context,
	order string,
	options ...Options,
) (*Result[RequirementsResult], error) {
	return perform[RequirementsResult](
		ctx,
		service.session,
		operation.VerificationForOrder,
		arguments{Path: map[string]string{"order": order}},
		checkOrderRequirements,
		options,
	)
}

// Submit sends the selected identity check, card check or both in the context
// of one order.
//
// Reference committed uploads in the appropriate fields. The result identifies
// submitted records and the remaining requirements. Submission may leave a
// check pending. If the response is lost, inspect the order requirements before
// reusing one-time uploads. Data.Submitted can contain either or both checks.
func (service *Verification) Submit(
	ctx context.Context,
	order string,
	input VerificationInput,
	options ...Options,
) (*Result[VerificationReceipt], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[VerificationReceipt](
		ctx,
		service.session,
		operation.VerificationSubmit,
		arguments{
			Path: map[string]string{"order": order},
			JSON: body,
		},
		checkVerificationReceipt,
		options,
	)
}

// Requirements looks up verification policy by order, route or payment system
// selection.
//
// Provide the context available at this stage of checkout. Order lookups also
// require verification-read permission. The returned identity and card policies
// describe what may block payment without creating a verification record. Use
// [Verification.ForOrder] when the order reference is already known.
func (service *Verification) Requirements(
	ctx context.Context,
	query VerificationQuery,
	options ...Options,
) (*Result[RequirementsResult], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[RequirementsResult](
		ctx,
		service.session,
		operation.VerificationRequirements,
		arguments{Query: values},
		checkRequirementsResult,
		options,
	)
}

// IdentityForm loads the current identity status and the installation's
// identity collection mode.
//
// In manual mode, build the form from the published keys, constraints and
// upload limits. In provider mode, use the authenticated handoff URL privately.
// An unavailable mode cannot accept a manual submission. Handle a nil form
// before accessing its fields or upload restrictions.
func (service *Verification) IdentityForm(
	ctx context.Context,
	options ...Options,
) (*Result[IdentityFormResult], error) {
	return perform[IdentityFormResult](
		ctx,
		service.session,
		operation.VerificationIdentityForm,
		arguments{},
		checkIdentityFormResult,
		options,
	)
}

// SubmitIdentity creates a manual identity verification from field answers and
// committed upload references.
//
// Group document IDs by the exact published field keys. Save the returned
// verification reference for status checks. A new record can await review, so
// check its actions before submitting replacement evidence. The installation
// can reject fields or files that no longer match its published form.
func (service *Verification) SubmitIdentity(
	ctx context.Context,
	input IdentityInput,
	options ...Options,
) (*Result[IdentityResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[IdentityResult](
		ctx,
		service.session,
		operation.VerificationSubmitIdentity,
		arguments{JSON: body},
		checkIdentityResult,
		options,
	)
}

// Identity retrieves the status and review details of an identity verification
// owned by the client.
//
// Keep the exact public identifier in the submission's UUID field. A numeric
// database ID is invalid. Review comments are private. Use the action endpoint to
// determine whether a rejection permits another submission.
func (service *Verification) Identity(
	ctx context.Context,
	verification string,
	options ...Options,
) (*Result[IdentityResult], error) {
	if !identityReference(verification) {
		return nil, validationError("a public identity verification reference is required")
	}
	return perform[IdentityResult](
		ctx,
		service.session,
		operation.VerificationIdentity,
		arguments{
			Path: map[string]string{"verification": verification},
		},
		checkIdentityFor(verification),
		options,
	)
}

// IdentityActions checks whether an identity verification should await review
// or may be resubmitted.
//
// Supply the public reference from IdentityVerification.UUID. The result
// pairs the current status with the allowed actions. Reading the actions
// does not restart the review or consume file references.
func (service *Verification) IdentityActions(
	ctx context.Context,
	verification string,
	options ...Options,
) (*Result[VerificationActionReport], error) {
	if !identityReference(verification) {
		return nil, validationError("a public identity verification reference is required")
	}
	return perform[VerificationActionReport](
		ctx,
		service.session,
		operation.VerificationIdentityActions,
		arguments{
			Path: map[string]string{"verification": verification},
		},
		checkIdentityActionsFor(verification),
		options,
	)
}

// SubmitCard creates a card or account verification using the primary committed
// photo and any allowed additional photos.
//
// Supply a number and either an order reference or a currency ID. The result
// includes a masked value and review state. If submission times out, check the
// order's current requirements before uploading the same evidence again. Do not
// log CardInput or the raw upload references.
func (service *Verification) SubmitCard(
	ctx context.Context,
	input CardInput,
	options ...Options,
) (*Result[CardResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[CardResult](
		ctx,
		service.session,
		operation.VerificationSubmitCard,
		arguments{JSON: body},
		checkCardResult,
		options,
	)
}

// Card reads the authenticated client's card verification by the reference
// returned when it was created.
//
// Inspect the masked account value, current status and any reviewer message.
// Protect the returned photo and preview references. The lookup does not start
// another review. The check must belong to the authenticated client.
func (service *Verification) Card(
	ctx context.Context,
	verification string,
	options ...Options,
) (*Result[CardResult], error) {
	return perform[CardResult](
		ctx,
		service.session,
		operation.VerificationCard,
		arguments{
			Path: map[string]string{"verification": verification},
		},
		checkCardResult,
		options,
	)
}

// CardActions reports the review and resubmission actions available for a card
// verification.
//
// Use these permissions when offering replacement photos after a rejection. A
// record waiting for review may disallow another submission. Recheck the
// actions if the state changes before the customer responds.
func (service *Verification) CardActions(
	ctx context.Context,
	verification string,
	options ...Options,
) (*Result[VerificationActionReport], error) {
	return perform[VerificationActionReport](
		ctx,
		service.session,
		operation.VerificationCardActions,
		arguments{
			Path: map[string]string{"verification": verification},
		},
		checkVerificationActions,
		options,
	)
}
