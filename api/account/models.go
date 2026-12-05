package account

import "github.com/iexexchanger/exchanger-sdk-go/api/platform"

// Balance contains exact decimal amounts in the currency used by the client's balance.
type Balance struct {
	Available string `json:"available"`
	Hold      string `json:"hold"`
	Currency  string `json:"currency"`
}

// OrderStatistics summarizes the current client's exchange orders.
type OrderStatistics struct {
	Total       int64   `json:"total"`
	Completed   int64   `json:"completed"`
	Rejected    int64   `json:"rejected"`
	Active      int64   `json:"active"`
	LastOrderAt *string `json:"last_order_at"`
}

// TokenSecurity describes the signature required and verified for the current request.
type TokenSecurity struct {
	HMACRequired       bool   `json:"hmac_required"`
	HMACVerified       bool   `json:"hmac_verified"`
	SignatureAlgorithm string `json:"signature_algorithm"`
}

// TokenSummary identifies the current API token without exposing its credentials.
type TokenSummary struct {
	ID           int64            `json:"id"`
	Name         string           `json:"name"`
	Scopes       []string         `json:"scopes"`
	ScopeDetails []platform.Scope `json:"scope_details"`
	Security     TokenSecurity    `json:"security"`
	LastUsedAt   *string          `json:"last_used_at"`
	ExpiresAt    *string          `json:"expires_at"`
}

// ProfileResult contains published account information and any scope-gated fields.
type ProfileResult struct {
	ID                int64           `json:"id"`
	Name              string          `json:"name"`
	Email             string          `json:"email"`
	Phone             *string         `json:"phone"`
	Locale            *string         `json:"locale"`
	IsEmailVerified   bool            `json:"is_email_verified"`
	IsAccountVerified bool            `json:"is_account_verified"`
	CreatedAt         *string         `json:"created_at"`
	LastActivityAt    *string         `json:"last_activity_at"`
	Balance           *Balance        `json:"balance"`
	Orders            OrderStatistics `json:"orders"`
	Token             *TokenSummary   `json:"api_token"`
}

// ReviewRequest identifies the owned order by either OrderID or TrackingID.
// Rating and the legacy RateSpeed field may be omitted to use the server default.
type ReviewRequest struct {
	Name       string `json:"name"`
	Text       string `json:"text"`
	Rating     int    `json:"rating,omitempty"`
	RateSpeed  int    `json:"rate_speed,omitempty"`
	OrderID    string `json:"order_id,omitempty"`
	TrackingID string `json:"tracking_id,omitempty"`
}

// ReviewStatus describes the publication state of a review.
type ReviewStatus struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	IsPublished bool   `json:"is_published"`
}

// ReviewOrderAmounts contains the exact incoming and outgoing order amounts.
type ReviewOrderAmounts struct {
	Give    string `json:"give"`
	Receive string `json:"receive"`
}

// ReviewOrder identifies an order linked to a review when the caller owns it.
type ReviewOrder struct {
	ID         int64              `json:"id"`
	PublicID   *string            `json:"public_id"`
	TrackingID *string            `json:"tracking_id"`
	Amounts    ReviewOrderAmounts `json:"amounts"`
}

// ReviewTimestamps contains the published creation and modification times.
type ReviewTimestamps struct {
	CreatedAt *string `json:"created_at"`
	UpdatedAt *string `json:"updated_at"`
}

// Review contains the submitted review and any order details disclosed to its owner.
type Review struct {
	ID         int64            `json:"id"`
	Status     ReviewStatus     `json:"status"`
	Name       *string          `json:"name"`
	Text       *string          `json:"text"`
	Rating     int              `json:"rating"`
	Order      *ReviewOrder     `json:"order"`
	Timestamps ReviewTimestamps `json:"timestamps"`
}

// ReviewResult contains the review created by the request.
type ReviewResult struct {
	Review Review `json:"review"`
}
