package exchanger

import (
	"encoding/json"
)

// APITokenSummarySecurity reports the installation's signature policy and whether
// the current request satisfied it.
//
// This projection contains no signing material.
type APITokenSummarySecurity struct {
	HMACRequired       bool   `json:"hmac_required"`
	HMACVerified       bool   `json:"hmac_verified"`
	SignatureAlgorithm string `json:"signature_algorithm"`
}

// APITokenSummary identifies the credential that authenticated this call.
//
// The owner can compare its scopes and expiration with the permissions required
// for a workflow.
type APITokenSummary struct {
	ID           int64                   `json:"id"`
	Name         string                  `json:"name"`
	Scopes       []string                `json:"scopes"`
	ScopeDetails []APIScope              `json:"scope_details"`
	Security     APITokenSummarySecurity `json:"security"`
	LastUsedAt   *string                 `json:"last_used_at"`
	ExpiresAt    *string                 `json:"expires_at"`
}

// AccountProfile describes the account associated with the current token.
//
// Contact details, activity and balance belong to that account and require private
// handling.
type AccountProfile struct {
	confidential
	ID       int64             `json:"id"`
	Name     string            `json:"name"`
	Email    string            `json:"email"`
	Balance  *PartnerBalance   `json:"balance"`
	Orders   json.RawMessage   `json:"orders"`
	APIToken **APITokenSummary `json:"api_token"`
}

// ReviewStatus describes the moderation decision for a review.
//
// Use the publication flag when selecting reviews for a public page.
type ReviewStatus struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	IsPublished bool   `json:"is_published"`
}

// Review contains feedback linked to a completed order.
//
// Check the moderation state before presenting it as a published review.
type Review struct {
	confidential
	ID         int64           `json:"id"`
	Status     ReviewStatus    `json:"status"`
	Name       *string         `json:"name"`
	Text       *string         `json:"text"`
	Rating     int64           `json:"rating"`
	Order      *OrderReference `json:"order"`
	Timestamps json.RawMessage `json:"timestamps"`
}

// ReviewResult contains the submitted customer review and its moderation status.
//
// Publication may occur after a separate moderation decision.
type ReviewResult struct {
	Review Review `json:"review"`
}
