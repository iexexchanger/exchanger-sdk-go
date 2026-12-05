package verification

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// CardRequest submits a card number and a committed upload intent for moderation.
// Use Order or OrderID to supply an owned order reference when the installation requires one.
type CardRequest struct {
	Order                 *string  `json:"order,omitempty"`
	OrderID               *string  `json:"order_id,omitempty"`
	CurrencyID            *int64   `json:"currency_id,omitempty"`
	CardNumber            string   `json:"card_number"`
	Name                  *string  `json:"name,omitempty"`
	FileIntent            string   `json:"file_intent"`
	AdditionalFileIntents []string `json:"additional_file_intents,omitempty"`
}

// CardFile contains the original and preview references for a verification image.
type CardFile struct {
	Image   *string `json:"image"`
	Preview *string `json:"preview"`
}

// AdditionalCardFile includes the public metadata of a supplementary image.
type AdditionalCardFile struct {
	CardFile
	OriginalName *string `json:"original_name"`
	MIME         *string `json:"mime"`
	Size         *int64  `json:"size"`
}

// CardVerification is the masked result of a submitted card check.
type CardVerification struct {
	ID              int64                `json:"id"`
	UUID            *string              `json:"uuid"`
	OrderID         *int64               `json:"order_id"`
	CurrencyID      *int64               `json:"currency_id"`
	Name            *string              `json:"name"`
	CardMask        string               `json:"card_mask"`
	Status          Status               `json:"status"`
	File            CardFile             `json:"file"`
	AdditionalFiles []AdditionalCardFile `json:"additional_files"`
	Message         *string              `json:"message"`
	CreatedAt       *string              `json:"created_at"`
	UpdatedAt       *string              `json:"updated_at"`
}

// CardResult contains the submitted or requested card verification.
type CardResult struct {
	Verification CardVerification `json:"verification"`
}

// CreateCard submits the card verification after the relevant files have been committed.
func (c *Client) CreateCard(ctx context.Context, input CardRequest, options ...api.RequestOptions) (api.Response[CardResult], error) {
	response, err := submit[CardResult](ctx, c, "/private/verifications/cards", input, options)
	return validateCardResult(response, err)
}

// Card reads an owned card verification by its public identifier.
func (c *Client) Card(ctx context.Context, id string, options ...api.RequestOptions) (api.Response[CardResult], error) {
	escapedID, err := httpclient.EscapePathSegment(id)
	if err != nil {
		return api.Response[CardResult]{}, err
	}
	response, err := read[CardResult](ctx, c, "/private/verifications/cards/"+escapedID, nil, options)
	return validateCardResult(response, err)
}

// CardActions reports which actions are available for a submitted card check.
func (c *Client) CardActions(ctx context.Context, id string, options ...api.RequestOptions) (api.Response[ActionsResult], error) {
	escapedID, err := httpclient.EscapePathSegment(id)
	if err != nil {
		return api.Response[ActionsResult]{}, err
	}
	response, err := read[ActionsResult](ctx, c, "/private/verifications/cards/"+escapedID+"/actions", nil, options)
	return validateActionsResult(response, err)
}
