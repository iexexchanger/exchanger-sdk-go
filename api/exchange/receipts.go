package exchange

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Receipt contains receipt metadata. The uploaded file content is not in this response.
type Receipt struct {
	ID        int64   `json:"id"`
	MIMEType  *string `json:"mime_type"`
	SizeBytes *int64  `json:"size_bytes"`
	CreatedAt *string `json:"created_at"`
}

// ReceiptPage contains one receipt page and the next after_id value, if any.
type ReceiptPage struct {
	Receipts    []Receipt `json:"receipts"`
	NextAfterID *int64    `json:"next_after_id"`
}

// ReceiptResult wraps the metadata recorded for the uploaded receipt.
type ReceiptResult struct {
	Receipt Receipt `json:"receipt"`
}

// Receipts lists order receipts. Send the previous NextAfterID as query
// after_id to continue, while retaining the same limit if one was supplied.
func (c *OrdersClient) Receipts(ctx context.Context, order string, query api.Query, options ...api.RequestOptions) (api.Response[ReceiptPage], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[ReceiptPage]{}, err
	}
	response, err := httpclient.Do[ReceiptPage](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: path + "/receipts",
		Signed: true, Query: query, Options: api.ResolveOptions(options...),
		MaxResultItems: httpclient.MaxPageItems, MaxResultItemsField: "receipts",
	})
	if err != nil {
		return response, err
	}

	// A missing cursor would look like a completed page to the caller, while
	// null explicitly means there are no more receipts.
	var fields map[string]json.RawMessage
	decodeError := json.Unmarshal(response.RawResult, &fields)
	_, cursorPresent := fields["next_after_id"]
	valid := decodeError == nil && response.Result.Receipts != nil && cursorPresent &&
		(response.Result.NextAfterID == nil || *response.Result.NextAfterID > 0)
	for _, receipt := range response.Result.Receipts {
		valid = valid && receipt.ID > 0
	}
	if !valid {
		return api.Response[ReceiptPage]{}, &api.ProtocolError{
			Reason: "invalid receipts result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// AttachReceipt associates one payment receipt with an order. Persist the key
// and upload input before sending it so the same operation can be replayed.
// A success response without a positive receipt ID is a protocol error.
func (c *OrdersClient) AttachReceipt(ctx context.Context, order string, file api.Upload, key string, options ...api.RequestOptions) (api.Response[ReceiptResult], error) {
	path, err := orderPath(ordersPath, order)
	if err != nil {
		return api.Response[ReceiptResult]{}, err
	}
	resolved := api.ResolveOptions(options...)
	resolved.IdempotencyKey = key
	response, err := httpclient.Do[ReceiptResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: path + "/receipts",
		Signed: true, File: &file, Options: resolved,
	})
	if err != nil {
		return response, err
	}
	if response.Result.Receipt.ID <= 0 {
		return api.Response[ReceiptResult]{}, &api.ProtocolError{
			Reason: "invalid receipt result", Metadata: response.Metadata,
		}
	}
	return response, nil
}
