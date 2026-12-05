package exchange

import (
	"context"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// OrderPayment summarizes the payment setup and deadlines retained on an order.
type OrderPayment struct {
	MerchantProvider *string               `json:"merchant_provider"`
	MerchantStatus   *string               `json:"merchant_status"`
	PaymentAddress   *string               `json:"payment_address"`
	IsWalletIssued   bool                  `json:"is_wallet_issued"`
	Timing           OrderPaymentTiming    `json:"timing"`
	RequestTiming    *RequestPaymentTiming `json:"request_timing"`
}

// OrderPaymentTiming records the current payment window and expiry policy.
type OrderPaymentTiming struct {
	DurationSeconds       int     `json:"duration_seconds"`
	StartedAt             *string `json:"started_at"`
	ExpiresAt             *string `json:"expires_at"`
	RemainingSeconds      *int    `json:"remaining_seconds"`
	Active                bool    `json:"active"`
	Overdue               bool    `json:"overdue"`
	Action                string  `json:"action"`
	ChangesStatusOnExpiry bool    `json:"changes_status_on_expiry"`
	ProcessedAt           *string `json:"processed_at"`
	Source                string  `json:"source"`
	Version               int     `json:"version"`
	IsSnapshot            bool    `json:"is_snapshot"`
	ServerTime            string  `json:"server_time"`
}

// RequestPaymentTiming describes the operator waiting period and the payment
// window for an order that requires payment preparation.
type RequestPaymentTiming struct {
	Mode                         string  `json:"mode"`
	IsPlanned                    bool    `json:"is_planned"`
	RequiresOperatorPlan         bool    `json:"requires_operator_plan"`
	TimerStart                   string  `json:"timer_start"`
	WaitMinutes                  int     `json:"wait_minutes"`
	WaitTotalSeconds             int     `json:"wait_total_seconds"`
	WaitStartedAt                *string `json:"wait_started_at"`
	WaitExpiresAt                *string `json:"wait_expires_at"`
	WaitRemainingSeconds         *int    `json:"wait_remaining_seconds"`
	WaitOverdue                  bool    `json:"wait_overdue"`
	PaymentMinutes               int     `json:"payment_minutes"`
	PaymentTotalSeconds          int     `json:"payment_total_seconds"`
	PaymentStartedAt             *string `json:"payment_started_at"`
	PaymentExpiresAt             *string `json:"payment_expires_at"`
	PaymentRemainingSeconds      *int    `json:"payment_remaining_seconds"`
	PaymentActive                bool    `json:"payment_active"`
	PaymentOverdue               bool    `json:"payment_overdue"`
	PaymentDeadlineAction        string  `json:"payment_deadline_action"`
	PaymentStatusChangesOnExpiry bool    `json:"payment_status_changes_on_expiry"`
	PaymentDeadlineProcessedAt   *string `json:"payment_deadline_processed_at"`
	PaymentDeadlineVersion       int     `json:"payment_deadline_version"`
	ServerTime                   string  `json:"server_time"`
}

// PaymentInstructionsResult wraps the payment instructions for an order.
type PaymentInstructionsResult struct {
	PaymentInstructions PaymentInstructions `json:"payment_instructions"`
}

// PaymentInstructions describes the current payment mode and amount due.
// Details is available from the read operation when the server has prepared payment.
type PaymentInstructions struct {
	TrackingID       string          `json:"tracking_id"`
	Status           string          `json:"status"`
	Mode             string          `json:"mode"`
	PaymentExpiresAt *string         `json:"payment_expires_at"`
	Amount           string          `json:"amount"`
	Currency         *string         `json:"currency"`
	Network          *string         `json:"network"`
	Details          *PaymentDetails `json:"details"`
}

// PaymentDetails holds either a checkout URL or the destination account with payment fields.
type PaymentDetails struct {
	CheckoutURL string         `json:"checkout_url"`
	Account     string         `json:"account"`
	Memo        *string        `json:"memo"`
	Bank        *string        `json:"bank"`
	Fields      []PaymentField `json:"fields"`
}

// PaymentField is one named value that the recipient requires for payment.
type PaymentField struct {
	Key     string  `json:"key"`
	Name    string  `json:"name"`
	Value   string  `json:"value"`
	Comment *string `json:"comment"`
}

// OrderPaymentStatus reports the provider's current payment state and the order it applies to.
type OrderPaymentStatus struct {
	Order   OrderIdentity   `json:"order"`
	Payment PaymentProgress `json:"payment"`
}

// PaymentProgress distinguishes ongoing checks from confirmed payment and records recent steps.
type PaymentProgress struct {
	Checking            bool                  `json:"checking"`
	ProviderConfirmed   bool                  `json:"provider_confirmed"`
	ProviderConfirmedAt *string               `json:"provider_confirmed_at"`
	CurrentStatus       *ProviderStatus       `json:"current_status"`
	Timeline            []PaymentTimelineItem `json:"timeline"`
	TimelineTruncated   bool                  `json:"timeline_truncated"`
}

// ProviderStatus describes the provider status currently recorded on an order.
type ProviderStatus struct {
	Key       string  `json:"key"`
	Value     int     `json:"value"`
	UpdatedAt *string `json:"updated_at"`
}

// PaymentTimelineItem represents one point in the recorded payment workflow.
type PaymentTimelineItem struct {
	Key         string  `json:"key"`
	StatusValue *int    `json:"status_value"`
	State       string  `json:"state"`
	OccurredAt  *string `json:"occurred_at"`
}

// PaymentStatus reads the independently recorded payment status and provider confirmation.
func (c *OrdersClient) PaymentStatus(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[OrderPaymentStatus], error) {
	return httpclient.Do[OrderPaymentStatus](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ordersPath, order) + "/payment-status", Signed: true, Options: api.ResolveOptions(options...),
	})
}

// PaymentInstructions reads the latest status and available checkout or transfer details.
func (c *OrdersClient) PaymentInstructions(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[PaymentInstructionsResult], error) {
	return httpclient.Do[PaymentInstructionsResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ordersPath, order) + "/payment-instructions",
		Signed: true, Options: api.ResolveOptions(options...),
	})
}

// PreparePayment starts payment preparation with an empty POST body. Read the
// resulting payment details with PaymentInstructions when the API marks them ready.
func (c *OrdersClient) PreparePayment(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[PaymentInstructionsResult], error) {
	return httpclient.Do[PaymentInstructionsResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: orderPath(ordersPath, order) + "/payment-instructions",
		Signed: true, Options: api.ResolveOptions(options...),
	})
}
