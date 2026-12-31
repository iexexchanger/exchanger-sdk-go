package exchanger

import (
	"encoding/json"
)

// PartnerExchangeOrder links a referral reward to the originating order and its
// exchange amounts.
//
// The order's public reference can be used for reconciliation.
type PartnerExchangeOrder struct {
	ID        int64   `json:"id"`
	PublicID  string  `json:"public_id"`
	StatusID  int64   `json:"status_id"`
	AmountIn  string  `json:"amount_in"`
	AmountOut string  `json:"amount_out"`
	Rate      *string `json:"rate"`
}

// PartnerProfile identifies the partner and the applicable program rates.
//
// Treat account details and negotiated percentages as private.
type PartnerProfile struct {
	confidential
	ID              int64       `json:"id"`
	Name            string      `json:"name"`
	Email           string      `json:"email"`
	Method          int64       `json:"method"`
	PersonalPercent json.Number `json:"personal_percent"`
	MaxPercent      json.Number `json:"max_percent"`
}

// PartnerReferralLink contains the partner's shareable URL and referral code.
//
// Use the URL returned by the installation to preserve its tracking format.
type PartnerReferralLink struct {
	ID        *int64  `json:"id"`
	Code      *string `json:"code"`
	URL       *string `json:"url"`
	CreatedAt *string `json:"created_at"`
}

// PartnerProgram defines the active referral tier, accrual threshold and rate.
//
// The server determines which exchanges qualify for a reward.
type PartnerProgram struct {
	ID             int64       `json:"id"`
	Name           *string     `json:"name"`
	Title          *string     `json:"title"`
	Description    *string     `json:"description"`
	Percent        json.Number `json:"percent"`
	MinimumAccrual string      `json:"minimum_accrual"`
}

// PartnerBalance separates available funds from amounts on hold in the reported
// balance currency.
//
// Only the available portion can contribute to a payout.
type PartnerBalance struct {
	Available string `json:"available"`
	Hold      string `json:"hold"`
	Currency  string `json:"currency"`
}

// PartnerStatisticsReferrals counts referred customers, those who earned a bonus
// and recent active accounts.
//
// The recent activity window is thirty days.
type PartnerStatisticsReferrals struct {
	Total            int64 `json:"total"`
	WithBonusOrders  int64 `json:"with_bonus_orders"`
	ActiveLast30Days int64 `json:"active_last_30_days"`
}

// PartnerBonusCurrencySummary groups confirmed referral earnings for one currency.
//
// Avoid combining totals from different currency groups without a conversion.
type PartnerBonusCurrencySummary struct {
	Currency          *string `json:"currency"`
	BonusSum          string  `json:"bonus_sum"`
	ConfirmedAccruals int64   `json:"confirmed_accruals"`
}

// PartnerStatisticsExchanges reports bonus-bearing orders over time.
//
// Inspect the per-currency totals before presenting aggregate earnings.
type PartnerStatisticsExchanges struct {
	BonusOrders           int64                         `json:"bonus_orders"`
	BonusOrdersInCurrency int64                         `json:"bonus_orders_in_currency"`
	Currency              *string                       `json:"currency"`
	TotalBonus            string                        `json:"total_bonus"`
	AvgBonus              string                        `json:"avg_bonus"`
	ByCurrency            []PartnerBonusCurrencySummary `json:"by_currency"`
	FirstBonusAt          *string                       `json:"first_bonus_at"`
	LastBonusAt           *string                       `json:"last_bonus_at"`
}

// PartnerPayoutCurrencySummary groups paid and pending withdrawals by currency.
//
// Keep each group independent when reporting balances.
type PartnerPayoutCurrencySummary struct {
	Currency      *string `json:"currency"`
	PaidAmount    string  `json:"paid_amount"`
	PendingAmount string  `json:"pending_amount"`
}

// PartnerPayoutStatistics reports withdrawal counts and amounts grouped by
// settlement state.
//
// Inspect the currency breakdown for multi-currency programs.
type PartnerPayoutStatistics struct {
	Total           int64                          `json:"total"`
	Paid            int64                          `json:"paid"`
	Pending         int64                          `json:"pending"`
	Rejected        int64                          `json:"rejected"`
	PaidAmount      string                         `json:"paid_amount"`
	PendingAmount   string                         `json:"pending_amount"`
	PaidCurrency    *string                        `json:"paid_currency"`
	PendingCurrency *string                        `json:"pending_currency"`
	ByCurrency      []PartnerPayoutCurrencySummary `json:"by_currency"`
}

// PartnerLedgerStatistics summarizes lifetime accruals and withdrawals, including
// the referral component.
//
// These totals can include funds already paid out.
type PartnerLedgerStatistics struct {
	ReferralTotalEarned    string `json:"referral_total_earned"`
	ReferralTotalWithdrawn string `json:"referral_total_withdrawn"`
	TotalEarned            string `json:"total_earned"`
	TotalWithdrawn         string `json:"total_withdrawn"`
}

// PartnerStatistics combines referral activity, bonus exchanges, payouts and
// ledger totals.
//
// Each section has its own currency and counting rules.
type PartnerStatistics struct {
	Referrals PartnerStatisticsReferrals `json:"referrals"`
	Exchanges PartnerStatisticsExchanges `json:"exchanges"`
	Payouts   PartnerPayoutStatistics    `json:"payouts"`
	Ledger    PartnerLedgerStatistics    `json:"ledger"`
}

// PartnerOverview collects the referral program, link, balance and statistics for
// the authenticated partner.
//
// Keep financial data private to the account.
type PartnerOverview struct {
	confidential
	Partner      PartnerProfile      `json:"partner"`
	ReferralLink PartnerReferralLink `json:"referral_link"`
	Program      *PartnerProgram     `json:"program"`
	Balance      PartnerBalance      `json:"balance"`
	Statistics   PartnerStatistics   `json:"statistics"`
}

// PartnerReport returns the partner's statistics together with the balance at the
// time of the request.
//
// Query again after a payout changes the available amount.
type PartnerReport struct {
	Balance    PartnerBalance    `json:"balance"`
	Statistics PartnerStatistics `json:"statistics"`
}

// PartnerReferralClient identifies the account that joined through a referral.
//
// Its creation time can differ from the referral record's timestamp.
type PartnerReferralClient struct {
	confidential
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	CreatedAt *string `json:"created_at"`
}

// PartnerReferralOrders summarizes a referred customer’s orders.
//
// A missing completion time can be expected when every order is still pending.
type PartnerReferralOrders struct {
	Total           int64   `json:"total"`
	Completed       int64   `json:"completed"`
	LastCompletedAt *string `json:"last_completed_at"`
}

// PartnerReferral associates one referred account with its order activity and
// referral date.
//
// Use the referral ID for stable pagination and reconciliation.
type PartnerReferral struct {
	ID        int64                  `json:"id"`
	Client    *PartnerReferralClient `json:"client"`
	Orders    PartnerReferralOrders  `json:"orders"`
	CreatedAt *string                `json:"created_at"`
}

// PartnerExchangeBonus reports the reward percentage and calculated amount for a
// qualifying exchange.
//
// Use the supplied currency for the recorded credit.
type PartnerExchangeBonus struct {
	Amount   string  `json:"amount"`
	Currency *string `json:"currency"`
	Percent  string  `json:"percent"`
}

// PartnerExchangeClient identifies the referred account associated with a ledger
// entry.
//
// Display personal data only where the partner is authorized to see it.
type PartnerExchangeClient struct {
	confidential
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// PartnerExchange records a referral ledger entry, including any reversal
// reference.
//
// Account for reversals when reconciling previously credited rewards.
type PartnerExchange struct {
	ID           int64                  `json:"id"`
	Status       string                 `json:"status"`
	IsReversal   bool                   `json:"is_reversal"`
	ReversalOfID *int64                 `json:"reversal_of_id"`
	Bonus        PartnerExchangeBonus   `json:"bonus"`
	Order        *PartnerExchangeOrder  `json:"order"`
	Client       *PartnerExchangeClient `json:"client"`
	AvailableAt  *string                `json:"available_at"`
	ConfirmedAt  *string                `json:"confirmed_at"`
	ReversedAt   *string                `json:"reversed_at"`
	CreatedAt    *string                `json:"created_at"`
}
