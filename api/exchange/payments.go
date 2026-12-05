package exchange

import (
	"bytes"
	"context"
	"encoding/json"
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
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[OrderPaymentStatus]{}, err
	}
	response, err := httpclient.Do[OrderPaymentStatus](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path + "/payment-status", Signed: true, Options: api.ResolveOptions(options...),
	})
	return validatePaymentStatus(response, err)
}

// PaymentInstructions reads the latest status and available checkout or transfer details.
func (c *OrdersClient) PaymentInstructions(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[PaymentInstructionsResult], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[PaymentInstructionsResult]{}, err
	}
	response, err := httpclient.Do[PaymentInstructionsResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path + "/payment-instructions",
		Signed: true, Options: api.ResolveOptions(options...),
	})
	return validatePaymentInstructions(response, err)
}

// PreparePayment starts payment preparation with an empty POST body. Read the
// resulting payment details with PaymentInstructions when the API marks them ready.
func (c *OrdersClient) PreparePayment(ctx context.Context, order string, options ...api.RequestOptions) (api.Response[PaymentInstructionsResult], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[PaymentInstructionsResult]{}, err
	}
	response, err := httpclient.Do[PaymentInstructionsResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: path + "/payment-instructions",
		Signed: true, Options: api.ResolveOptions(options...),
	})
	return validatePaymentInstructions(response, err)
}

// validatePaymentStatus rejects a successful response that cannot be tied to
// an order or omits the payment state. Pointer fields distinguish missing and
// null JSON booleans from legitimate false values without constraining future
// provider status codes or an empty transition timeline.
func validatePaymentStatus(response api.Response[OrderPaymentStatus], err error) (api.Response[OrderPaymentStatus], error) {
	if err != nil {
		return response, err
	}

	var required struct {
		Payment *struct {
			Checking            *bool           `json:"checking"`
			ProviderConfirmed   *bool           `json:"provider_confirmed"`
			ProviderConfirmedAt json.RawMessage `json:"provider_confirmed_at"`
			CurrentStatus       json.RawMessage `json:"current_status"`
			Timeline            json.RawMessage `json:"timeline"`
			TimelineTruncated   *bool           `json:"timeline_truncated"`
		} `json:"payment"`
	}
	decodeError := json.Unmarshal(response.RawResult, &required)
	if response.Result.Order.PublicID == "" || decodeError != nil || required.Payment == nil ||
		required.Payment.Checking == nil || required.Payment.ProviderConfirmed == nil ||
		required.Payment.ProviderConfirmedAt == nil || required.Payment.CurrentStatus == nil ||
		required.Payment.Timeline == nil || bytes.Equal(bytes.TrimSpace(required.Payment.Timeline), []byte("null")) ||
		required.Payment.TimelineTruncated == nil {
		return api.Response[OrderPaymentStatus]{}, &api.ProtocolError{
			Reason: "invalid payment status result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// validatePaymentInstructions requires the order reference, state, mode and
// exact amount that drive a caller's next payment action. An empty historical
// tracking ID is valid when the field is present. Details may be null while
// the server prepares payment, and unknown nonempty statuses remain visible.
func validatePaymentInstructions(response api.Response[PaymentInstructionsResult], err error) (api.Response[PaymentInstructionsResult], error) {
	if err != nil {
		return response, err
	}

	var required struct {
		PaymentInstructions *struct {
			TrackingID *string `json:"tracking_id"`
		} `json:"payment_instructions"`
	}
	decodeError := json.Unmarshal(response.RawResult, &required)
	instructions := response.Result.PaymentInstructions
	if decodeError != nil || required.PaymentInstructions == nil || required.PaymentInstructions.TrackingID == nil ||
		instructions.Status == "" || instructions.Mode == "" || instructions.Amount == "" {
		return api.Response[PaymentInstructionsResult]{}, &api.ProtocolError{
			Reason: "invalid payment instructions result", Metadata: response.Metadata,
		}
	}
	return response, nil
}
