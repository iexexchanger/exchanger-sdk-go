package exchanger

// PaymentDetailField carries one named payment instruction such as a memo.
//
// Present the supplied value exactly and keep its explanatory comment beside it.
type PaymentDetailField struct {
	Key     string  `json:"key"`
	Name    string  `json:"name"`
	Value   string  `json:"value"`
	Comment *string `json:"comment"`
}

// ExchangePaymentInstructions describes the destination, amount and deadline for
// the customer's payment.
//
// Reach this information only through an authorized order view.
type ExchangePaymentInstructions struct {
	confidential
	TrackingID       string          `json:"tracking_id"`
	Status           string          `json:"status"`
	Mode             string          `json:"mode"`
	PaymentExpiresAt *string         `json:"payment_expires_at"`
	Amount           string          `json:"amount"`
	Currency         *string         `json:"currency"`
	Network          *string         `json:"network"`
	Details          *PaymentDetails `json:"details"`
}

// PaymentInstructions returns the payment destination and any required reference
// values.
//
// Show these only within the authenticated customer session.
type PaymentInstructions struct {
	confidential
	PaymentInstructions ExchangePaymentInstructions `json:"payment_instructions"`
}

// ProviderState identifies the provider status in effect at the recorded update
// time.
//
// Read the separate confirmation flag before treating the payment as settled.
type ProviderState struct {
	Key       string  `json:"key"`
	Value     int64   `json:"value"`
	UpdatedAt *string `json:"updated_at"`
}

// OrderPaymentTimelineItem describes one transition in the stored payment history.
//
// The timestamp may be unavailable for earlier observations.
type OrderPaymentTimelineItem struct {
	Key         string  `json:"key"`
	StatusValue *int64  `json:"status_value"`
	State       string  `json:"state"`
	OccurredAt  *string `json:"occurred_at"`
}

// PaymentProgress tracks the provider's confirmation and recent changes to payment
// state.
//
// When the timeline is truncated, the first entry can be partway through the
// payment.
type PaymentProgress struct {
	Checking            bool                       `json:"checking"`
	ProviderConfirmed   bool                       `json:"provider_confirmed"`
	ProviderConfirmedAt *string                    `json:"provider_confirmed_at"`
	CurrentStatus       *ProviderState             `json:"current_status"`
	Timeline            []OrderPaymentTimelineItem `json:"timeline"`
	TimelineTruncated   bool                       `json:"timeline_truncated"`
}

// ExchangeOrderPaymentStatus pairs an order reference with the payment provider's
// latest observations.
//
// Use it to refresh payment progress independently of the order form.
type ExchangeOrderPaymentStatus struct {
	Order   ExchangeOrderIdentity `json:"order"`
	Payment PaymentProgress       `json:"payment"`
}

// ExchangeOrderReceipt identifies proof of payment stored for an order.
//
// A successful attachment confirms storage only, while settlement is reported
// separately.
type ExchangeOrderReceipt struct {
	ID        int64   `json:"id"`
	MIMEType  *string `json:"mime_type"`
	SizeBytes *int64  `json:"size_bytes"`
	CreatedAt *string `json:"created_at"`
}

// ExchangeOrderReceipts lists stored proofs of payment in after-ID order.
//
// Continue with the supplied next ID and stop once it is absent.
type ExchangeOrderReceipts struct {
	Receipts    []ExchangeOrderReceipt `json:"receipts"`
	NextAfterID *int64                 `json:"next_after_id"`
}

// ReceiptResult identifies the receipt accepted by the order.
//
// Use this record to reconcile a retry before attaching another document.
type ReceiptResult struct {
	Receipt ExchangeOrderReceipt `json:"receipt"`
}
