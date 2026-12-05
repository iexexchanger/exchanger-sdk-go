package verification

import (
	"bytes"
	"encoding/json"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// invalidVerificationResult retains the HTTP metadata when a successful
// envelope omits data needed to identify or continue a verification.
func invalidVerificationResult(metadata api.Metadata, reason string) error {
	return &api.ProtocolError{Reason: reason, Metadata: metadata}
}

// validateUploadIntentResult requires the durable identity and state returned
// by create, read, and commit. Zero upload limits remain valid when a pending
// intent is no longer available under the installation's current policy.
func validateUploadIntentResult(response api.Response[UploadIntentResult], err error) (api.Response[UploadIntentResult], error) {
	if err != nil {
		return response, err
	}
	intent := response.Result.UploadIntent
	if intent.ID <= 0 || intent.UUID == "" || intent.Purpose == "" || intent.Status == "" {
		return api.Response[UploadIntentResult]{}, invalidVerificationResult(response.Metadata, "invalid upload intent result")
	}
	return response, nil
}

// validIdentityVerification checks the identifier and decision needed to
// track a submitted identity check, while allowing legacy nullable identity
// details and a missing UUID.
func validIdentityVerification(verification IdentityVerification) bool {
	return verification.ID > 0 && verification.Status.Key != ""
}

// validateIdentityResult rejects an unusable identity create or read receipt.
func validateIdentityResult(response api.Response[IdentityResult], err error) (api.Response[IdentityResult], error) {
	if err != nil {
		return response, err
	}
	if !validIdentityVerification(response.Result.Verification) {
		return api.Response[IdentityResult]{}, invalidVerificationResult(response.Metadata, "invalid identity verification result")
	}
	return response, nil
}

// validCardVerification checks the durable identity and decision. A historical
// card with an empty stored number may have an empty server-generated mask.
func validCardVerification(verification CardVerification) bool {
	return verification.ID > 0 && verification.Status.Key != ""
}

// validateCardResult rejects an unusable card create or read receipt.
func validateCardResult(response api.Response[CardResult], err error) (api.Response[CardResult], error) {
	if err != nil {
		return response, err
	}
	if !validCardVerification(response.Result.Verification) {
		return api.Response[CardResult]{}, invalidVerificationResult(response.Metadata, "invalid card verification result")
	}
	return response, nil
}

// validateActionsResult requires both action booleans to be present on the
// wire, distinguishing a legitimate false decision from an omitted decision.
func validateActionsResult(response api.Response[ActionsResult], err error) (api.Response[ActionsResult], error) {
	if err != nil {
		return response, err
	}
	var required struct {
		Actions *struct {
			AllowedActions *struct {
				WaitReview *struct {
					Allowed *bool `json:"allowed"`
				} `json:"wait_review"`
				ResubmitAfterReject *struct {
					Allowed *bool `json:"allowed"`
				} `json:"resubmit_after_reject"`
			} `json:"allowed_actions"`
		} `json:"actions"`
	}
	decodeError := json.Unmarshal(response.RawResult, &required)
	if response.Result.Actions.Status.Key == "" || decodeError != nil || required.Actions == nil ||
		required.Actions.AllowedActions == nil || required.Actions.AllowedActions.WaitReview == nil ||
		required.Actions.AllowedActions.WaitReview.Allowed == nil ||
		required.Actions.AllowedActions.ResubmitAfterReject == nil ||
		required.Actions.AllowedActions.ResubmitAfterReject.Allowed == nil {
		return api.Response[ActionsResult]{}, invalidVerificationResult(response.Metadata, "invalid verification actions result")
	}
	return response, nil
}

// validateIdentityRequirementsResult requires the current identity state and
// mode. A nil form or handoff URL is valid for unavailable and provider flows.
func validateIdentityRequirementsResult(response api.Response[IdentityRequirementsResult], err error) (api.Response[IdentityRequirementsResult], error) {
	if err != nil {
		return response, err
	}
	requirements := response.Result.Requirements
	if requirements.Mode == "" || requirements.Current.Key == "" {
		return api.Response[IdentityRequirementsResult]{}, invalidVerificationResult(response.Metadata, "invalid identity requirements result")
	}
	return response, nil
}

// validRequirements checks both current decisions and the route or order to
// which they apply. False required/allowed flags and absent optional files
// remain valid.
func validRequirements(requirements RequirementSet) bool {
	if requirements.Identity.Current.Key == "" || requirements.Card.Current.Key == "" {
		return false
	}
	if requirements.RouteID != nil && *requirements.RouteID > 0 {
		return true
	}
	var order struct {
		ID int64 `json:"id"`
	}
	return json.Unmarshal(requirements.Order, &order) == nil && order.ID > 0
}

// validateRequirementsResult rejects a success envelope that cannot identify
// the route or order whose current verification decisions were returned.
func validateRequirementsResult(response api.Response[RequirementsResult], err error) (api.Response[RequirementsResult], error) {
	if err != nil {
		return response, err
	}
	if !validRequirements(response.Result.Requirements) {
		return api.Response[RequirementsResult]{}, invalidVerificationResult(response.Metadata, "invalid verification requirements result")
	}
	return response, nil
}

// validateOrderSubmitResult accepts either documented empty submitted form
// while requiring a current order decision and usable created check receipts.
func validateOrderSubmitResult(response api.Response[OrderSubmitResult], err error) (api.Response[OrderSubmitResult], error) {
	if err != nil {
		return response, err
	}
	var required struct {
		Submitted json.RawMessage `json:"submitted"`
	}
	decodeError := json.Unmarshal(response.RawResult, &required)
	if decodeError != nil || len(required.Submitted) == 0 ||
		bytes.Equal(bytes.TrimSpace(required.Submitted), []byte("null")) ||
		!validRequirements(response.Result.Requirements) ||
		(response.Result.Submitted.Identity != nil && !validIdentityVerification(*response.Result.Submitted.Identity)) ||
		(response.Result.Submitted.Card != nil && !validCardVerification(*response.Result.Submitted.Card)) {
		return api.Response[OrderSubmitResult]{}, invalidVerificationResult(response.Metadata, "invalid order verification result")
	}
	return response, nil
}
