package verification

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// IdentityRequest provides values keyed by a published form and its upload intent IDs.
// Field values may be strings, numbers, booleans, arrays, or null. Use FullName
// and FileIntents only with a form that supports the legacy representation.
type IdentityRequest struct {
	Fields             map[string]any      `json:"fields,omitempty"`
	FileIntentsByField map[string][]string `json:"file_intents_by_field,omitempty"`
	FullName           *string             `json:"full_name,omitempty"`
	FileIntents        []string            `json:"file_intents,omitempty"`
}

// FieldOption contains the label and submitted value of a selection item.
type FieldOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// FieldValidation describes the published limits for a field in the identity form.
type FieldValidation struct {
	Min      *int     `json:"min"`
	Max      *int     `json:"max"`
	Regex    *string  `json:"regex"`
	MIMEs    []string `json:"mimes"`
	MaxMB    *int     `json:"max_mb"`
	MaxFiles *int     `json:"max_files"`
}

// UnmarshalJSON accepts the empty-array form emitted when a field has no rules.
func (v *FieldValidation) UnmarshalJSON(data []byte) error {
	type fields FieldValidation
	return decodeFieldsOrEmptyArray(data, (*fields)(v))
}

// IdentityField defines one input, upload field, or instructional field.
type IdentityField struct {
	Key         string          `json:"key"`
	Type        string          `json:"type"`
	Label       string          `json:"label"`
	Placeholder *string         `json:"placeholder"`
	HelpText    *string         `json:"help_text"`
	Required    bool            `json:"required"`
	Sort        int             `json:"sort"`
	Options     []FieldOption   `json:"options"`
	Validation  FieldValidation `json:"validation"`
}

// IdentityUpload describes the upload intent policy for the current form.
type IdentityUpload struct {
	Purpose    string   `json:"purpose"`
	Endpoint   string   `json:"endpoint"`
	Extensions []string `json:"extensions"`
	MaxBytes   int64    `json:"max_bytes"`
}

// IdentityForm is the current published template for manual identity submissions.
type IdentityForm struct {
	ID          *int64          `json:"id"`
	Name        string          `json:"name"`
	Description *string         `json:"description"`
	Purpose     string          `json:"purpose"`
	Version     int             `json:"version"`
	Fields      []IdentityField `json:"fields"`
	Upload      IdentityUpload  `json:"upload"`
}

// IdentityRequirementSet reports current identity status and how to continue.
// Form is available for manual verification and HandoffURL may direct the user to a provider.
type IdentityRequirementSet struct {
	Mode       string        `json:"mode"`
	Current    Status        `json:"current"`
	Form       *IdentityForm `json:"form"`
	HandoffURL *string       `json:"handoff_url"`
}

// IdentityRequirementsResult contains the current owner's identity verification requirements.
type IdentityRequirementsResult struct {
	Requirements IdentityRequirementSet `json:"requirements"`
}

// IdentityReview describes the moderator's decision when disclosed to the caller.
type IdentityReview struct {
	Reason     *string `json:"reason"`
	Comment    *string `json:"comment"`
	ReviewedAt *string `json:"reviewed_at"`
}

// IdentityVerification describes one submitted identity check.
type IdentityVerification struct {
	ID        int64          `json:"id"`
	UUID      *string        `json:"uuid"`
	Source    string         `json:"source"`
	Purpose   string         `json:"purpose"`
	FullName  *string        `json:"full_name"`
	Files     []string       `json:"files"`
	Status    Status         `json:"status"`
	Review    IdentityReview `json:"review"`
	CreatedAt *string        `json:"created_at"`
	UpdatedAt *string        `json:"updated_at"`
}

// IdentityResult contains the submitted or requested identity verification.
type IdentityResult struct {
	Verification IdentityVerification `json:"verification"`
}

// ActionState reports whether the server currently permits a verification action.
type ActionState struct {
	Allowed bool `json:"allowed"`
}

// AllowedActions describes how an identity or card verification can proceed.
type AllowedActions struct {
	WaitReview          ActionState `json:"wait_review"`
	ResubmitAfterReject ActionState `json:"resubmit_after_reject"`
}

// VerificationActions contains the check's current status and permitted actions.
type VerificationActions struct {
	Status         Status         `json:"status"`
	AllowedActions AllowedActions `json:"allowed_actions"`
}

// ActionsResult contains the current action availability.
type ActionsResult struct {
	Actions VerificationActions `json:"actions"`
}

// IdentityRequirements reads the active manual form or provider handoff for the current client.
func (c *Client) IdentityRequirements(ctx context.Context, options ...api.RequestOptions) (api.Response[IdentityRequirementsResult], error) {
	response, err := read[IdentityRequirementsResult](ctx, c, "/private/verifications/identity", nil, options)
	return validateIdentityRequirementsResult(response, err)
}

// CreateIdentity submits the client's identity verification for review.
func (c *Client) CreateIdentity(ctx context.Context, input IdentityRequest, options ...api.RequestOptions) (api.Response[IdentityResult], error) {
	response, err := submit[IdentityResult](ctx, c, "/private/verifications/identity", input, options)
	return validateIdentityResult(response, err)
}

// Identity reads an owned identity verification by UUID or supported legacy ID.
func (c *Client) Identity(ctx context.Context, id string, options ...api.RequestOptions) (api.Response[IdentityResult], error) {
	escapedID, err := httpclient.EscapePathSegment(id)
	if err != nil {
		return api.Response[IdentityResult]{}, err
	}
	response, err := read[IdentityResult](ctx, c, "/private/verifications/identity/"+escapedID, nil, options)
	return validateIdentityResult(response, err)
}

// IdentityActions reads the current options for continuing an identity verification.
func (c *Client) IdentityActions(ctx context.Context, id string, options ...api.RequestOptions) (api.Response[ActionsResult], error) {
	escapedID, err := httpclient.EscapePathSegment(id)
	if err != nil {
		return api.Response[ActionsResult]{}, err
	}
	response, err := read[ActionsResult](ctx, c, "/private/verifications/identity/"+escapedID+"/actions", nil, options)
	return validateActionsResult(response, err)
}
