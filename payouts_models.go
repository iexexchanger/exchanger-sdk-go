package exchanger

// PayoutOptionsBalance compares the available partner balance with the minimum
// withdrawal.
//
// A positive balance alone does not establish payout eligibility.
type PayoutOptionsBalance struct {
	Available     string `json:"available"`
	Currency      string `json:"currency"`
	MinimumPayout string `json:"minimum_payout"`
	CanRequest    bool   `json:"can_request"`
	Precision     int64  `json:"precision"`
}

// PartnerPayoutMethodWallet describes the wallet format and accepted length of a
// payout destination.
//
// Apply the mask when collecting the customer's address.
type PartnerPayoutMethodWallet struct {
	Mask      string `json:"mask"`
	MinLength int64  `json:"min_length"`
	MaxLength int64  `json:"max_length"`
}

// PayoutFees separates the percentage and fixed fee components of a withdrawal.
//
// Read the calculated preview before showing the final terms.
type PayoutFees struct {
	Percent string `json:"percent"`
	Fixed   string `json:"fixed"`
}

// PartnerPayoutMethod describes the wallet requirements, precision and charges of
// an available withdrawal method.
//
// Preview the amount before requesting a payout.
type PartnerPayoutMethod struct {
	CurrencyID  int64                     `json:"currency_id"`
	Payment     string                    `json:"payment"`
	Code        string                    `json:"code"`
	Designation string                    `json:"designation"`
	Precision   int64                     `json:"precision"`
	Wallet      PartnerPayoutMethodWallet `json:"wallet"`
	Fees        PayoutFees                `json:"fees"`
}

// PayoutOptions lists destinations available for partner withdrawals.
//
// Check the account's payout eligibility as well as each wallet format.
type PayoutOptions struct {
	Balance              PayoutOptionsBalance  `json:"balance"`
	ConfirmationRequired bool                  `json:"confirmation_required"`
	Methods              []PartnerPayoutMethod `json:"methods"`
}

// PartnerPayoutAmount pairs the requested payout amount with its value in the
// accounting currency.
//
// Keep both strings at their original precision.
type PartnerPayoutAmount struct {
	Requested    string `json:"requested"`
	Base         string `json:"base"`
	BaseCurrency string `json:"base_currency"`
}

// PartnerPayoutCurrency describes the destination currency of an existing payout.
//
// Optional details can be absent when the catalog entry is no longer available.
type PartnerPayoutCurrency struct {
	ID          int64   `json:"id"`
	Payment     *string `json:"payment"`
	Code        *string `json:"code"`
	Designation *string `json:"designation"`
}

// PartnerPayout tracks a withdrawal request through verification, payment or
// rejection.
//
// Preserve its ID to reconcile an uncertain response before retrying.
type PartnerPayout struct {
	confidential
	ID         int64                  `json:"id"`
	Status     string                 `json:"status"`
	Amount     PartnerPayoutAmount    `json:"amount"`
	Currency   *PartnerPayoutCurrency `json:"currency"`
	Wallet     *string                `json:"wallet"`
	Reason     *string                `json:"reason"`
	CreatedAt  *string                `json:"created_at"`
	VerifiedAt *string                `json:"verified_at"`
	UpdatedAt  *string                `json:"updated_at"`
	RejectedAt *string                `json:"rejected_at"`
}

// PayoutDetail pairs one withdrawal with its confirmation requirement.
//
// Inspect the payout state before displaying the next action.
type PayoutDetail struct {
	Payout               PartnerPayout `json:"payout"`
	ConfirmationRequired bool          `json:"confirmation_required"`
}

// PayoutReceipt reports the accepted withdrawal and any remaining confirmation
// step.
//
// Store the payout ID alongside the operation key to reconcile retries.
type PayoutReceipt struct {
	confidential
	Payout               PartnerPayout `json:"payout"`
	ConfirmationRequired bool          `json:"confirmation_required"`
	Replayed             bool          `json:"replayed"`
}

// PartnerPayoutPreviewCurrency identifies the payment system and currency used to
// calculate a withdrawal preview.
//
// Submit the same currency ID when accepting it.
type PartnerPayoutPreviewCurrency struct {
	ID          int64   `json:"id"`
	Code        string  `json:"code"`
	Payment     *string `json:"payment"`
	Designation *string `json:"designation"`
}

// PartnerPayoutPreview estimates the destination amount and fees before a
// withdrawal.
//
// Check whether the request will require an additional confirmation.
type PartnerPayoutPreview struct {
	Amount               PartnerPayoutAmount          `json:"amount"`
	Currency             PartnerPayoutPreviewCurrency `json:"currency"`
	Fees                 PayoutFees                   `json:"fees"`
	Precision            int64                        `json:"precision"`
	ConfirmationRequired bool                         `json:"confirmation_required"`
	CalculatedAt         string                       `json:"calculated_at"`
}

// PreviewResult shows the estimated withdrawal terms before any funds move.
//
// Recalculate the preview when the customer changes the destination amount.
type PreviewResult struct {
	Preview PartnerPayoutPreview `json:"preview"`
}
