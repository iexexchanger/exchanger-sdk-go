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

// PayoutMethods returns the allowed methods and current payout balance. It
// reports a protocol error if the response omits exact balance or fee values.
func (c *Client) PayoutMethods(ctx context.Context, options ...api.RequestOptions) (api.Response[PayoutMethodsResult], error) {
	response, err := read[PayoutMethodsResult](ctx, c, "/private/partner/payout-methods", nil, options, 0)
	if err != nil {
		return response, err
	}

	methods := response.Result
	if methods.Balance.Available == "" || methods.Balance.MinimumPayout == "" || methods.Methods == nil {
		return api.Response[PayoutMethodsResult]{}, &api.ProtocolError{
			Reason: "invalid payout methods result", Metadata: response.Metadata,
		}
	}
	for _, method := range methods.Methods {
		if method.CurrencyID <= 0 || method.Fees.Percent == "" || method.Fees.Fixed == "" {
			return api.Response[PayoutMethodsResult]{}, &api.ProtocolError{
				Reason: "invalid payout methods result", Metadata: response.Metadata,
			}
		}
	}

	return response, nil
}

// Payouts lists existing withdrawals with optional filters and pagination.
// Each returned item must retain its durable identity and exact amounts.
func (c *Client) Payouts(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Payout], error) {
	response, err := read[[]Payout](ctx, c, "/private/partner/payouts", query, options, httpclient.MaxPageItems)
	if err != nil {
		return response, err
	}
	for _, payout := range response.Result {
		if !validHistoricalPayout(payout) {
			return api.Response[[]Payout]{}, &api.ProtocolError{
				Reason: "invalid payout list result", Metadata: response.Metadata,
			}
		}
	}
	return response, nil
}

// Payout reads an existing withdrawal by its numeric identifier. Historical
// payouts may have an empty base currency code, but their identity and exact
// amount strings must be present.
func (c *Client) Payout(ctx context.Context, id int64, options ...api.RequestOptions) (api.Response[PayoutResult], error) {
	response, err := read[PayoutResult](ctx, c, "/private/partner/payouts/"+strconv.FormatInt(id, 10), nil, options, 0)
	if err != nil {
		return response, err
	}

	// Historical payouts may lack a base currency code, but always retain
	// their durable identity and both exact amount strings.
	if !validHistoricalPayout(response.Result.Payout) {
		return api.Response[PayoutResult]{}, &api.ProtocolError{
			Reason: "invalid payout result", Metadata: response.Metadata,
		}
	}

	return response, nil
}

// validHistoricalPayout requires the fields retained for every recorded
// payout. Its base currency may be empty on old records without a snapshot.
func validHistoricalPayout(payout Payout) bool {
	return payout.ID > 0 && payout.Status != "" &&
		payout.Amount.Requested != "" && payout.Amount.Base != ""
}

// PreviewPayout estimates fees and the amount to send using the current exchange rate.
// It neither reserves funds nor fixes the rate for a later request. Missing
// exact amounts, fees or currency identity yield a protocol error.
func (c *Client) PreviewPayout(ctx context.Context, input PayoutRequest, options ...api.RequestOptions) (api.Response[PayoutPreviewResult], error) {
	if err := input.validateAmount(); err != nil {
		return api.Response[PayoutPreviewResult]{}, err
	}

	response, err := httpclient.Do[PayoutPreviewResult](ctx, c.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    "/private/partner/payouts/preview",
		Signed:  true,
		Body:    input,
		Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}

	preview := response.Result.Preview
	if preview.Amount.Requested == "" || preview.Amount.Base == "" ||
		preview.Amount.BaseCurrency == "" || preview.Currency.ID <= 0 ||
		preview.Currency.Code == nil || *preview.Currency.Code == "" || preview.Fees.Percent == "" ||
		preview.Fees.Fixed == "" || preview.CalculatedAt == "" {
		return api.Response[PayoutPreviewResult]{}, &api.ProtocolError{
			Reason: "invalid payout preview result", Metadata: response.Metadata,
		}
	}

	return response, nil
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
	response, err := httpclient.Do[PayoutReceipt](ctx, c.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    "/private/partner/payouts",
		Signed:  true,
		Body:    input,
		Options: requestOptions,
	})
	if err != nil {
		return response, err
	}
	if response.Result.Payout.ID <= 0 || response.Result.Payout.Status == "" ||
		response.Result.Payout.Amount.Requested == "" || response.Result.Payout.Amount.Base == "" ||
		response.Result.Payout.Amount.BaseCurrency == "" {
		return api.Response[PayoutReceipt]{}, &api.ProtocolError{
			Reason: "invalid payout result", Metadata: response.Metadata,
		}
	}
	return response, nil
}
