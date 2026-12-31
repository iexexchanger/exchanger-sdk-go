package exchanger

import (
	"encoding/json"
)

// VerificationStatus identifies the verification and its decision state.
//
// Use the final approval flag before considering the requirement satisfied.
type VerificationStatus struct {
	ID               *int64 `json:"id"`
	Key              string `json:"key"`
	Label            string `json:"label"`
	IsFinalApproved  bool   `json:"is_final_approved"`
	VerificationID   *int64 `json:"verification_id"`
	VerificationUUID string `json:"verification_uuid"`
}

// IdentityRequirements explains the account verification requirement for an order.
//
// A current submission can satisfy the rule or leave payment blocked pending
// review.
type IdentityRequirements struct {
	Required       bool               `json:"required"`
	Mode           *string            `json:"mode"`
	Description    *string            `json:"description"`
	Current        VerificationStatus `json:"current"`
	CreateEndpoint string             `json:"create_endpoint"`
	BlocksPayment  bool               `json:"blocks_payment"`
	CanSubmit      bool               `json:"can_submit"`
	Flow           string             `json:"flow"`
}

// CardVerificationAdditionalPhotos specifies the permitted count, size and media
// types of supporting card images.
//
// Apply these limits before staging the additional files.
type CardVerificationAdditionalPhotos struct {
	Enabled           bool     `json:"enabled"`
	MaxCount          int64    `json:"max_count"`
	MaxFileSizeMB     int64    `json:"max_file_size_mb"`
	AcceptedMIMETypes []string `json:"accepted_mime_types"`
}

// CardRequirements explains when a card check blocks payment and whether a new
// submission is permitted.
//
// Inspect the current check before requesting another photo.
type CardRequirements struct {
	Required         bool                             `json:"required"`
	Mode             *int64                           `json:"mode"`
	Description      *string                          `json:"description"`
	Settings         json.RawMessage                  `json:"settings"`
	AdditionalPhotos CardVerificationAdditionalPhotos `json:"additional_photos"`
	Current          VerificationStatus               `json:"current"`
	CreateEndpoint   string                           `json:"create_endpoint"`
	BlocksPayment    bool                             `json:"blocks_payment"`
	CanSubmit        bool                             `json:"can_submit"`
}

// VerificationRequirements combines the identity, card and file requirements for a
// direction or order.
//
// Use these requirements to determine what can proceed before payment.
type VerificationRequirements struct {
	RouteID  *int64               `json:"route_id"`
	Order    *OrderReference      `json:"order"`
	Identity IdentityRequirements `json:"identity"`
	Card     CardRequirements     `json:"card"`
	Files    json.RawMessage      `json:"files"`
}

// RequirementsResult returns verification rules for the supplied context.
//
// Route-level eligibility can differ from the checks attached to a specific order.
type RequirementsResult struct {
	Requirements VerificationRequirements `json:"requirements"`
}

// VerificationReceipt reports which checks an order submission initiated and what
// requirements remain.
//
// An accepted submission may still be waiting for review.
type VerificationReceipt struct {
	Submitted    SubmittedChecks          `json:"submitted"`
	Requirements VerificationRequirements `json:"requirements"`
}

// IdentityVerificationField defines one input on the published identity form.
//
// Bind answers to the field key even if the translated label changes.
type IdentityVerificationField struct {
	Key         string          `json:"key"`
	Type        string          `json:"type"`
	Label       string          `json:"label"`
	Placeholder *string         `json:"placeholder"`
	HelpText    *string         `json:"help_text"`
	Required    bool            `json:"required"`
	Sort        int64           `json:"sort"`
	Options     []FieldOption   `json:"options"`
	Validation  ValidationRules `json:"validation"`
}

// IdentityUpload describes how to stage documents for the active identity form.
//
// Use its purpose and byte limit when creating the upload intent.
type IdentityUpload struct {
	Purpose    string   `json:"purpose"`
	Endpoint   string   `json:"endpoint"`
	Extensions []string `json:"extensions"`
	MaxBytes   int64    `json:"max_bytes"`
}

// IdentityVerificationForm describes a versioned collection of identity fields and
// upload rules.
//
// Read the current form before collecting personal information.
type IdentityVerificationForm struct {
	ID          *int64                      `json:"id"`
	Name        string                      `json:"name"`
	Description *string                     `json:"description"`
	Purpose     string                      `json:"purpose"`
	Version     int64                       `json:"version"`
	Fields      []IdentityVerificationField `json:"fields"`
	Upload      IdentityUpload              `json:"upload"`
}

// IdentityVerificationRequirements selects the verification flow for this
// installation.
//
// Depending on its mode, the customer may need a hosted handoff or a local
// submission.
type IdentityVerificationRequirements struct {
	Mode       string                    `json:"mode"`
	Current    VerificationStatus        `json:"current"`
	Form       *IdentityVerificationForm `json:"form"`
	HandoffURL *string                   `json:"handoff_url"`
}

// IdentityFormResult provides the currently available identity verification flow.
//
// Inspect the mode before displaying a local form or offering a hosted handoff.
type IdentityFormResult struct {
	Requirements IdentityVerificationRequirements `json:"requirements"`
}

// IdentityReview contains the review decision's timestamp, reason and optional
// comment.
//
// Keep the reviewer feedback visible only to the account owner.
type IdentityReview struct {
	Reason     *string `json:"reason"`
	Comment    *string `json:"comment"`
	ReviewedAt *string `json:"reviewed_at"`
}

// IdentityVerification tracks the status and review of an identity submission.
//
// Pass UUID unchanged to follow-up calls. It contains an opaque public
// submission identifier and does not follow the format of upload UUIDs.
// Source identifies the manual_kyc submission workflow.
type IdentityVerification struct {
	confidential
	ID        int64              `json:"id"`
	UUID      string             `json:"uuid"`
	Source    string             `json:"source"`
	Purpose   string             `json:"purpose"`
	Status    VerificationStatus `json:"status"`
	Review    IdentityReview     `json:"review"`
	CreatedAt *string            `json:"created_at"`
	UpdatedAt *string            `json:"updated_at"`
}

// IdentityResult contains the submitted identity record and its latest review
// status.
//
// Retain the UUID for subsequent lookups.
type IdentityResult struct {
	confidential
	Verification IdentityVerification `json:"verification"`
}

// ActionPermission indicates whether the current verification state permits one
// specific action.
//
// Refresh the action list when the review status changes.
type ActionPermission struct {
	Allowed bool `json:"allowed"`
}

// ReviewPermissions separates waiting for a decision from resubmitting after a
// rejection.
//
// The receiver can enable the relevant form control by checking its individual
// permission.
type ReviewPermissions struct {
	WaitReview          ActionPermission `json:"wait_review"`
	ResubmitAfterReject ActionPermission `json:"resubmit_after_reject"`
}

// VerificationActionState associates the current review state with the actions
// offered to the customer.
//
// Refresh it after a decision before presenting resubmission.
type VerificationActionState struct {
	Status         VerificationStatus `json:"status"`
	AllowedActions ReviewPermissions  `json:"allowed_actions"`
}

// VerificationActionReport returns the actions associated with a particular
// review.
//
// Refresh the result before offering a correction or resubmission.
type VerificationActionReport struct {
	Actions VerificationActionState `json:"actions"`
}

// CardVerificationFile provides the full and preview locations for the primary
// card image.
//
// Keep these links within the authorized review flow.
type CardVerificationFile struct {
	Image   *string `json:"image"`
	Preview *string `json:"preview"`
}

// CardVerificationAdditionalFile describes one supplementary card image, including
// its preview and upload metadata.
//
// Treat both image locations as private.
type CardVerificationAdditionalFile struct {
	Image        *string `json:"image"`
	Preview      *string `json:"preview"`
	OriginalName *string `json:"original_name"`
	MIME         *string `json:"mime"`
	Size         *int64  `json:"size"`
}

// CardVerification tracks a submitted payment card through review.
//
// The response provides a masked card number and may include private image links.
type CardVerification struct {
	confidential
	ID              int64                            `json:"id"`
	UUID            *string                          `json:"uuid"`
	OrderID         *int64                           `json:"order_id"`
	CurrencyID      *int64                           `json:"currency_id"`
	Name            *string                          `json:"name"`
	CardMask        string                           `json:"card_mask"`
	Status          VerificationStatus               `json:"status"`
	File            CardVerificationFile             `json:"file"`
	AdditionalFiles []CardVerificationAdditionalFile `json:"additional_files"`
	Message         *string                          `json:"message"`
	CreatedAt       *string                          `json:"created_at"`
	UpdatedAt       *string                          `json:"updated_at"`
}

// CardResult wraps the card verification returned by submission or lookup.
//
// Keep the verification ID so later status checks refer to the same review.
type CardResult struct {
	confidential
	Verification CardVerification `json:"verification"`
}
