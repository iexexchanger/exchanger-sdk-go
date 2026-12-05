package partner

import "encoding/json"

// Balance contains exact decimal values in the partner's base currency.
type Balance struct {
	Available string `json:"available"`
	Hold      string `json:"hold"`
	Currency  string `json:"currency"`
}

// ClientIdentity identifies a client disclosed to the partner.
type ClientIdentity struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Partner identifies the partner and the percentages configured for their program.
type Partner struct {
	ClientIdentity
	Method          int         `json:"method"`
	PersonalPercent json.Number `json:"personal_percent"`
	MaxPercent      json.Number `json:"max_percent"`
}

// ReferralLink contains the current referral code and public link if assigned.
type ReferralLink struct {
	ID        *int64  `json:"id"`
	Code      *string `json:"code"`
	URL       *string `json:"url"`
	CreatedAt *string `json:"created_at"`
}

// Program describes the program and its exact minimum accrual threshold.
type Program struct {
	ID             int64       `json:"id"`
	Name           *string     `json:"name"`
	Title          *string     `json:"title"`
	Description    *string     `json:"description"`
	Percent        json.Number `json:"percent"`
	MinimumAccrual string      `json:"minimum_accrual"`
}

// ReferralStatistics counts referrals and their recent exchange activity.
type ReferralStatistics struct {
	Total            int64 `json:"total"`
	WithBonusOrders  int64 `json:"with_bonus_orders"`
	ActiveLast30Days int64 `json:"active_last_30_days"`
}

// BonusCurrencySummary describes confirmed accruals for one currency.
type BonusCurrencySummary struct {
	Currency          *string `json:"currency"`
	BonusSum          string  `json:"bonus_sum"`
	ConfirmedAccruals int64   `json:"confirmed_accruals"`
}

// ExchangeStatistics tracks bonus accruals and their exact amounts.
type ExchangeStatistics struct {
	BonusOrders           int64                  `json:"bonus_orders"`
	BonusOrdersInCurrency int64                  `json:"bonus_orders_in_currency"`
	Currency              *string                `json:"currency"`
	TotalBonus            string                 `json:"total_bonus"`
	AverageBonus          string                 `json:"avg_bonus"`
	ByCurrency            []BonusCurrencySummary `json:"by_currency"`
	FirstBonusAt          *string                `json:"first_bonus_at"`
	LastBonusAt           *string                `json:"last_bonus_at"`
}

// PayoutCurrencySummary separates settled and pending amounts for one currency.
type PayoutCurrencySummary struct {
	Currency      *string `json:"currency"`
	PaidAmount    string  `json:"paid_amount"`
	PendingAmount string  `json:"pending_amount"`
}

// PayoutStatistics counts requests by state and reports exact totals.
type PayoutStatistics struct {
	Total           int64                   `json:"total"`
	Paid            int64                   `json:"paid"`
	Pending         int64                   `json:"pending"`
	Rejected        int64                   `json:"rejected"`
	PaidAmount      string                  `json:"paid_amount"`
	PendingAmount   string                  `json:"pending_amount"`
	PaidCurrency    *string                 `json:"paid_currency"`
	PendingCurrency *string                 `json:"pending_currency"`
	ByCurrency      []PayoutCurrencySummary `json:"by_currency"`
}

// LedgerStatistics reports exact referral and overall ledger totals.
type LedgerStatistics struct {
	ReferralTotalEarned    string `json:"referral_total_earned"`
	ReferralTotalWithdrawn string `json:"referral_total_withdrawn"`
	TotalEarned            string `json:"total_earned"`
	TotalWithdrawn         string `json:"total_withdrawn"`
}

// Statistics contains aggregate metrics for the current partner.
type Statistics struct {
	Referrals ReferralStatistics `json:"referrals"`
	Exchanges ExchangeStatistics `json:"exchanges"`
	Payouts   PayoutStatistics   `json:"payouts"`
	Ledger    LedgerStatistics   `json:"ledger"`
}

// StatisticsResult combines the partner balance with available statistics.
type StatisticsResult struct {
	Balance    Balance    `json:"balance"`
	Statistics Statistics `json:"statistics"`
}

// ProfileResult adds partner identity and referral configuration to statistics.
type ProfileResult struct {
	Partner      Partner      `json:"partner"`
	ReferralLink ReferralLink `json:"referral_link"`
	Program      *Program     `json:"program"`
	StatisticsResult
}

// ReferralClient identifies a referral and includes their registration timestamp when known.
type ReferralClient struct {
	ClientIdentity
	CreatedAt *string `json:"created_at"`
}

// ReferralOrders summarizes the exchange activity of a referred client.
type ReferralOrders struct {
	Total           int64   `json:"total"`
	Completed       int64   `json:"completed"`
	LastCompletedAt *string `json:"last_completed_at"`
}

// Referral links a referred account to order statistics and a referral timestamp.
type Referral struct {
	ID        int64           `json:"id"`
	Client    *ReferralClient `json:"client"`
	Orders    ReferralOrders  `json:"orders"`
	CreatedAt *string         `json:"created_at"`
}

// ExchangeOrder describes the source exchange order with exact amounts and rate.
type ExchangeOrder struct {
	ID        int64   `json:"id"`
	PublicID  string  `json:"public_id"`
	StatusID  int64   `json:"status_id"`
	AmountIn  string  `json:"amount_in"`
	AmountOut string  `json:"amount_out"`
	Rate      *string `json:"rate"`
}

// ExchangeBonus reports the amount, currency, and percentage of one bonus.
type ExchangeBonus struct {
	Amount   string  `json:"amount"`
	Currency *string `json:"currency"`
	Percent  string  `json:"percent"`
}

// Exchange describes a historical accrual or reversal in the partner ledger.
// The underlying order and client may be absent.
type Exchange struct {
	ID           int64           `json:"id"`
	Status       string          `json:"status"`
	IsReversal   bool            `json:"is_reversal"`
	ReversalOfID *int64          `json:"reversal_of_id"`
	Bonus        ExchangeBonus   `json:"bonus"`
	Order        *ExchangeOrder  `json:"order"`
	Client       *ClientIdentity `json:"client"`
	AvailableAt  *string         `json:"available_at"`
	ConfirmedAt  *string         `json:"confirmed_at"`
	ReversedAt   *string         `json:"reversed_at"`
	CreatedAt    *string         `json:"created_at"`
}
