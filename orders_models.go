package exchanger

import (
	"encoding/json"
)

// CashHandoverSnapshot captures the cash collection or delivery arrangement chosen
// for an existing order.
//
// The saved location can differ from today's office catalog.
type CashHandoverSnapshot struct {
	Version         int64   `json:"version"`
	Method          string  `json:"method"`
	DirectionCityID int64   `json:"direction_city_id"`
	CityID          int64   `json:"city_id"`
	OfficeID        *int64  `json:"office_id"`
	OfficeName      *string `json:"office_name"`
	Address         *string `json:"address"`
}

// OrderState describes the current order status and its finality.
//
// Use the stable key when branching and the supplied name for display.
type OrderState struct {
	ID            int64   `json:"id"`
	Key           string  `json:"key"`
	Name          string  `json:"name"`
	Reason        *string `json:"reason"`
	IsFinal       bool    `json:"is_final"`
	IsPaymentFlow bool    `json:"is_payment_flow"`
	IsProblem     bool    `json:"is_problem"`
}

// OrderAmounts reports the agreed amounts and rate, including commission-adjusted
// amounts where available.
//
// Preserve the decimal strings during reconciliation.
type OrderAmounts struct {
	Give                  string  `json:"give"`
	Receive               string  `json:"receive"`
	Rate                  *string `json:"rate"`
	GiveWithCommission    *string `json:"give_with_commission"`
	ReceiveWithCommission *string `json:"receive_with_commission"`
}

// OrderCurrencies identifies the sending and receiving currencies of an existing
// order.
//
// Interpret the recorded amounts in this direction.
type OrderCurrencies struct {
	From *CurrencySummary `json:"from"`
	To   *CurrencySummary `json:"to"`
}

// OrderDirection records the route selected at order creation.
//
// Its ID is useful for reconciling an order with the route catalog.
type OrderDirection struct {
	ID   *int64  `json:"id"`
	Name *string `json:"name"`
}

// OrderCustomer contains private contact and payment details supplied for an
// order.
//
// Restrict access to the customer and authorized operators.
type OrderCustomer struct {
	confidential
	Email         *string `json:"email"`
	Phone         *string `json:"phone"`
	FromRequisite *string `json:"from_requisite"`
	ToRequisite   *string `json:"to_requisite"`
}

// OrderPaymentTiming captures the server's payment clock and expiry policy.
//
// Use the reported server time to display a countdown without assuming local clock
// agreement.
type OrderPaymentTiming struct {
	DurationSeconds       int64   `json:"duration_seconds"`
	StartedAt             *string `json:"started_at"`
	ExpiresAt             *string `json:"expires_at"`
	RemainingSeconds      *int64  `json:"remaining_seconds"`
	Active                bool    `json:"active"`
	Overdue               bool    `json:"overdue"`
	Action                string  `json:"action"`
	ChangesStatusOnExpiry bool    `json:"changes_status_on_expiry"`
	ProcessedAt           *string `json:"processed_at"`
	Source                string  `json:"source"`
	Version               int64   `json:"version"`
	IsSnapshot            bool    `json:"is_snapshot"`
	ServerTime            string  `json:"server_time"`
}

// OrderRequestPaymentTiming separates the initial wait interval from the payment
// deadline.
//
// Honor operator planning requirements before showing an active payment timer.
type OrderRequestPaymentTiming struct {
	Mode                         string  `json:"mode"`
	IsPlanned                    bool    `json:"is_planned"`
	RequiresOperatorPlan         bool    `json:"requires_operator_plan"`
	TimerStart                   string  `json:"timer_start"`
	WaitMinutes                  int64   `json:"wait_minutes"`
	WaitTotalSeconds             int64   `json:"wait_total_seconds"`
	WaitStartedAt                *string `json:"wait_started_at"`
	WaitExpiresAt                *string `json:"wait_expires_at"`
	WaitRemainingSeconds         *int64  `json:"wait_remaining_seconds"`
	WaitOverdue                  bool    `json:"wait_overdue"`
	PaymentMinutes               int64   `json:"payment_minutes"`
	PaymentTotalSeconds          int64   `json:"payment_total_seconds"`
	PaymentStartedAt             *string `json:"payment_started_at"`
	PaymentExpiresAt             *string `json:"payment_expires_at"`
	PaymentRemainingSeconds      *int64  `json:"payment_remaining_seconds"`
	PaymentActive                bool    `json:"payment_active"`
	PaymentOverdue               bool    `json:"payment_overdue"`
	PaymentDeadlineAction        string  `json:"payment_deadline_action"`
	PaymentStatusChangesOnExpiry bool    `json:"payment_status_changes_on_expiry"`
	PaymentDeadlineProcessedAt   *string `json:"payment_deadline_processed_at"`
	PaymentDeadlineVersion       int64   `json:"payment_deadline_version"`
	ServerTime                   string  `json:"server_time"`
}

// OrderPayment summarizes payment preparation, timing and provider state.
//
// An issued destination alone provides no evidence of settlement.
type OrderPayment struct {
	MerchantProvider *string                    `json:"merchant_provider"`
	MerchantStatus   *string                    `json:"merchant_status"`
	PaymentAddress   *string                    `json:"payment_address"`
	IsWalletIssued   bool                       `json:"is_wallet_issued"`
	Timing           OrderPaymentTiming         `json:"timing"`
	RequestTiming    *OrderRequestPaymentTiming `json:"request_timing"`
}

// OrderFlags summarizes operational conditions such as archival, suspension and
// automatic payment checks.
//
// Consult the action list before changing the order.
type OrderFlags struct {
	IsArchive          bool `json:"is_archive"`
	IsFrozen           bool `json:"is_frozen"`
	IsNewUser          bool `json:"is_new_user"`
	IsAutoCheckPayment bool `json:"is_auto_check_payment"`
}

// OrderTimestamps records milestones reached by an order.
//
// An absent completion or archive timestamp means that milestone was not reported.
type OrderTimestamps struct {
	CreatedAt   *string `json:"created_at"`
	UpdatedAt   *string `json:"updated_at"`
	StartedAt   *string `json:"started_at"`
	CompletedAt *string `json:"completed_at"`
	ArchivedAt  *string `json:"archived_at"`
}

// Order represents an existing exchange order.
//
// Use its public ID to read status and actions, and keep the customer's requisites
// out of application logs.
type Order struct {
	confidential
	ID           int64                 `json:"id"`
	PublicID     string                `json:"public_id"`
	TrackingID   *string               `json:"tracking_id"`
	CashHandover *CashHandoverSnapshot `json:"cash_handover"`
	Status       OrderState            `json:"status"`
	Amounts      OrderAmounts          `json:"amounts"`
	Currencies   OrderCurrencies       `json:"currencies"`
	Direction    OrderDirection        `json:"direction"`
	Customer     OrderCustomer         `json:"customer"`
	Payment      OrderPayment          `json:"payment"`
	Flags        OrderFlags            `json:"flags"`
	Timestamps   OrderTimestamps       `json:"timestamps"`
}

// OrderStatus combines the latest state with the order it belongs to.
//
// Use the compact summary endpoint when only a public status refresh is needed.
type OrderStatus struct {
	Status OrderState `json:"status"`
	Order  Order      `json:"order"`
}

// OrderTransition identifies a possible destination status by its numeric ID or
// key.
//
// The allowed actions describe how a transition can be requested.
type OrderTransition struct {
	ID  int64  `json:"id"`
	Key string `json:"key"`
}

// OrderActions lists the actions and transitions offered for an order's current
// state.
//
// Refresh after a mutation because eligibility may have changed.
type OrderActions struct {
	Status         OrderState                  `json:"status"`
	AllowedActions Dictionary[json.RawMessage] `json:"allowed_actions"`
	Transitions    []OrderTransition           `json:"transitions"`
	Requirements   VerificationRequirements    `json:"requirements"`
}

// ActionReport returns the actions the current account can take on an order.
//
// Read the eligibility of the specific action before displaying it.
type ActionReport struct {
	Actions OrderActions `json:"actions"`
}

// ExchangeOrderIdentity identifies an order using its public reference and
// optional tracking code.
//
// A customer can use these references without the internal database ID.
type ExchangeOrderIdentity struct {
	PublicID   string  `json:"public_id"`
	TrackingID *string `json:"tracking_id"`
}

// ExchangeOrderStatusSummary captures the latest public status and its update time
// for lightweight polling.
//
// Fetch the full order when more context is needed.
type ExchangeOrderStatusSummary struct {
	Order     ExchangeOrderIdentity `json:"order"`
	Status    OrderState            `json:"status"`
	UpdatedAt *string               `json:"updated_at"`
}
