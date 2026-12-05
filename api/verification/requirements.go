package verification

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Status describes the current decision and any identifier usable in later requests.
type Status struct {
	ID               *int64 `json:"id"`
	Key              string `json:"key"`
	Label            string `json:"label"`
	IsFinalApproved  bool   `json:"is_final_approved"`
	VerificationID   *int64 `json:"verification_id"`
	VerificationUUID string `json:"verification_uuid"`
}

// IdentityRequirement describes the identity check applied to a route or order.
type IdentityRequirement struct {
	Required       bool    `json:"required"`
	Mode           *string `json:"mode"`
	Description    *string `json:"description"`
	Current        Status  `json:"current"`
	CreateEndpoint string  `json:"create_endpoint"`
	BlocksPayment  *bool   `json:"blocks_payment"`
	CanSubmit      *bool   `json:"can_submit"`
	Flow           *string `json:"flow"`
}

// CardAdditionalPhotos describes optional supplementary images and their upload limits.
type CardAdditionalPhotos struct {
	Enabled           bool     `json:"enabled"`
	MaxCount          int      `json:"max_count"`
	MaxFileSizeMB     int      `json:"max_file_size_mb"`
	AcceptedMIMETypes []string `json:"accepted_mime_types"`
}

// CardRequirement describes the current card check and configuration for a route or order.
type CardRequirement struct {
	Required         bool                  `json:"required"`
	Mode             *int                  `json:"mode"`
	Description      *string               `json:"description"`
	Settings         json.RawMessage       `json:"settings"`
	AdditionalPhotos *CardAdditionalPhotos `json:"additional_photos"`
	Current          Status                `json:"current"`
	CreateEndpoint   string                `json:"create_endpoint"`
	BlocksPayment    *bool                 `json:"blocks_payment"`
	CanSubmit        *bool                 `json:"can_submit"`
}

// RequirementSet describes identity, card, and file requirements for a route or order.
// Order and file metadata are open objects owned by the installation.
type RequirementSet struct {
	RouteID  *int64              `json:"route_id"`
	Order    json.RawMessage     `json:"order"`
	Identity IdentityRequirement `json:"identity"`
	Card     CardRequirement     `json:"card"`
	Files    json.RawMessage     `json:"files"`
}

// RequirementsResult includes the current route or order requirements.
type RequirementsResult struct {
	Requirements RequirementSet `json:"requirements"`
}

// OrderRequest submits an identity or card check, or both, for one authorized order.
type OrderRequest struct {
	Identity *IdentityRequest `json:"identity,omitempty"`
	Card     *CardRequest     `json:"card,omitempty"`
}

// SubmittedChecks contains the checks created by the order submission.
// Older responses use an empty array when there are no submitted checks.
type SubmittedChecks struct {
	Identity *IdentityVerification `json:"identity"`
	Card     *CardVerification     `json:"card"`
}

// UnmarshalJSON accepts the empty-array form and the object containing the submitted checks.
func (s *SubmittedChecks) UnmarshalJSON(data []byte) error {
	type fields SubmittedChecks
	return decodeFieldsOrEmptyArray(data, (*fields)(s))
}

// OrderSubmitResult contains the created checks and the current requirements.
type OrderSubmitResult struct {
	Submitted    SubmittedChecks `json:"submitted"`
	Requirements RequirementSet  `json:"requirements"`
}

// decodeFieldsOrEmptyArray maps the server's two empty forms to the same typed result.
func decodeFieldsOrEmptyArray(data []byte, target any) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var values []json.RawMessage
		if err := json.Unmarshal(trimmed, &values); err != nil {
			return err
		}
		if len(values) == 0 {
			trimmed = []byte("{}")
		}
	}

	return json.Unmarshal(trimmed, target)
}

// Requirements reads the checks required by a route or an owned order.
// Use route_id or the paired payment system IDs for a route, or order for an order.
func (c *Client) Requirements(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[RequirementsResult], error) {
	response, err := read[RequirementsResult](ctx, c, "/private/verifications/requirements", query, options)
	return validateRequirementsResult(response, err)
}

// OrderRequirements reads identity and card requirements for an owned order identifier.
func (c *Client) OrderRequirements(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[RequirementsResult], error) {
	escapedOrder, err := httpclient.EscapePathSegment(order)
	if err != nil {
		return api.Response[RequirementsResult]{}, err
	}
	response, err := read[RequirementsResult](ctx, c, "/private/exchange/orders/"+escapedOrder+"/verifications", nil, options)
	return validateRequirementsResult(response, err)
}

// SubmitOrder submits checks using the order's current verification settings.
func (c *Client) SubmitOrder(ctx context.Context, order string, input OrderRequest, options ...api.RequestOptions) (api.Response[OrderSubmitResult], error) {
	escapedOrder, err := httpclient.EscapePathSegment(order)
	if err != nil {
		return api.Response[OrderSubmitResult]{}, err
	}
	response, err := submit[OrderSubmitResult](ctx, c, "/private/exchange/orders/"+escapedOrder+"/verifications/submit", input, options)
	return validateOrderSubmitResult(response, err)
}
