package partner

import (
	"context"
	"net/http"
	"regexp"
	"strconv"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

var payoutAmountPattern = regexp.MustCompile(`^[0-9]{1,30}(\.[0-9]{1,18})?$`)

// PayoutRequest describes a withdrawal from the partner's available balance.
// Amount is an exact decimal in the base currency. A nil Amount omits the field
// and asks the server to use the entire available balance.
type PayoutRequest struct {
	CurrencyID int64   `json:"currency_id"`
	Wallet     string  `json:"wallet"`
	Amount     *string `json:"amount,omitempty"`
}

// validateAmount prevents empty or malformed text from becoming a full-balance withdrawal.
func (r PayoutRequest) validateAmount() error {
	if r.Amount != nil && !payoutAmountPattern.MatchString(*r.Amount) {
		return &api.RequestError{Reason: "payout amount must be a decimal string with up to 30 integer and 18 fractional digits"}
	}

	return nil
}

// PayoutBalance reports the current base balance and the minimum payout.
type PayoutBalance struct {
	Available     string `json:"available"`
	Currency      string `json:"currency"`
	MinimumPayout string `json:"minimum_payout"`
	CanRequest    bool   `json:"can_request"`
	Precision     int    `json:"precision"`
}

// WalletRules describe the input mask and accepted length range of a payout address.
type WalletRules struct {
	Mask      string `json:"mask"`
	MinLength int    `json:"min_length"`
	MaxLength int    `json:"max_length"`
}

// PayoutFees contains the percentage and fixed fee as exact decimal values.
type PayoutFees struct {
	Percent string `json:"percent"`
	Fixed   string `json:"fixed"`
}

// PayoutMethod describes an available currency and its wallet and fee rules.
type PayoutMethod struct {
	CurrencyID  int64       `json:"currency_id"`
	Payment     string      `json:"payment"`
	Code        string      `json:"code"`
	Designation string      `json:"designation"`
	Wallet      WalletRules `json:"wallet"`
	Fees        PayoutFees  `json:"fees"`
	Precision   int         `json:"precision"`
}

// PayoutMethodsResult contains payment options and the current withdrawal limit.
type PayoutMethodsResult struct {
	Balance              PayoutBalance  `json:"balance"`
	ConfirmationRequired bool           `json:"confirmation_required"`
	Methods              []PayoutMethod `json:"methods"`
}

// PayoutAmount distinguishes the amount sent from the exact debit in the base currency.
type PayoutAmount struct {
	Requested    string `json:"requested"`
	Base         string `json:"base"`
	BaseCurrency string `json:"base_currency"`
}

// PayoutCurrency identifies the immutable payout currency selection.
// Descriptive fields may be absent in older records.
type PayoutCurrency struct {
	ID          int64   `json:"id"`
	Payment     *string `json:"payment"`
	Code        *string `json:"code"`
	Designation *string `json:"designation"`
}

// Payout is a withdrawal request and its recorded outcome.
type Payout struct {
	ID         int64           `json:"id"`
	Status     string          `json:"status"`
	Amount     PayoutAmount    `json:"amount"`
	Currency   *PayoutCurrency `json:"currency"`
	Wallet     *string         `json:"wallet"`
	Reason     *string         `json:"reason"`
	CreatedAt  *string         `json:"created_at"`
	UpdatedAt  *string         `json:"updated_at"`
	VerifiedAt *string         `json:"verified_at"`
	RejectedAt *string         `json:"rejected_at"`
}

// PayoutResult contains a payout and whether it requires confirmation.
type PayoutResult struct {
	Payout               Payout `json:"payout"`
	ConfirmationRequired bool   `json:"confirmation_required"`
}

// PayoutReceipt reports a created or replayed request with its confirmation state.
type PayoutReceipt struct {
	PayoutResult
	Replayed bool `json:"replayed"`
}

// PayoutPreview estimates requested and base amounts without reserving funds.
type PayoutPreview struct {
	Amount               PayoutAmount   `json:"amount"`
	Currency             PayoutCurrency `json:"currency"`
	Fees                 PayoutFees     `json:"fees"`
	Precision            int            `json:"precision"`
	ConfirmationRequired bool           `json:"confirmation_required"`
	CalculatedAt         string         `json:"calculated_at"`
}

// PayoutPreviewResult contains the estimated outcome of a payout.
type PayoutPreviewResult struct {
	Preview PayoutPreview `json:"preview"`
}

// PayoutMethods returns the allowed methods and current payout balance.
func (c *Client) PayoutMethods(ctx context.Context, options ...api.RequestOptions) (api.Response[PayoutMethodsResult], error) {
	return read[PayoutMethodsResult](ctx, c, "/private/partner/payout-methods", nil, options)
}

// Payouts lists existing withdrawals with optional filters and pagination.
func (c *Client) Payouts(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Payout], error) {
	return read[[]Payout](ctx, c, "/private/partner/payouts", query, options)
}

// Payout reads an existing withdrawal by its numeric identifier.
func (c *Client) Payout(ctx context.Context, id int64, options ...api.RequestOptions) (api.Response[PayoutResult], error) {
	return read[PayoutResult](ctx, c, "/private/partner/payouts/"+strconv.FormatInt(id, 10), nil, options)
}

// PreviewPayout estimates fees and the amount to send using the current exchange rate.
// It neither reserves funds nor fixes the rate for a later request.
func (c *Client) PreviewPayout(ctx context.Context, input PayoutRequest, options ...api.RequestOptions) (api.Response[PayoutPreviewResult], error) {
	if err := input.validateAmount(); err != nil {
		return api.Response[PayoutPreviewResult]{}, err
	}

	return httpclient.Do[PayoutPreviewResult](ctx, c.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    "/private/partner/payouts/preview",
		Signed:  true,
		Body:    input,
		Options: api.ResolveOptions(options...),
	})
}

// CreatePayout submits a withdrawal and may reserve funds. Persist the key and
// the input before sending and reuse both when the outcome is ambiguous.
// Creating a payout with a nil Amount requests the entire available balance.
func (c *Client) CreatePayout(ctx context.Context, input PayoutRequest, key string, options ...api.RequestOptions) (api.Response[PayoutReceipt], error) {
	if err := input.validateAmount(); err != nil {
		return api.Response[PayoutReceipt]{}, err
	}

	requestOptions := api.ResolveOptions(options...)
	requestOptions.IdempotencyKey = key
	return httpclient.Do[PayoutReceipt](ctx, c.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    "/private/partner/payouts",
		Signed:  true,
		Body:    input,
		Options: requestOptions,
	})
}
