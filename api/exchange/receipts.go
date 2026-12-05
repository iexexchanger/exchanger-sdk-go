package exchange

import (
	"context"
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
	return httpclient.Do[ReceiptPage](ctx, c.executor, httpclient.Request{
		Method: http.MethodGet, Path: orderPath(ordersPath, order) + "/receipts",
		Signed: true, Query: query, Options: api.ResolveOptions(options...),
	})
}

// AttachReceipt associates one payment receipt with an order. Persist the key
// and upload input before sending it so the same operation can be replayed.
func (c *OrdersClient) AttachReceipt(ctx context.Context, order string, file api.Upload, key string, options ...api.RequestOptions) (api.Response[ReceiptResult], error) {
	resolved := api.ResolveOptions(options...)
	resolved.IdempotencyKey = key
	return httpclient.Do[ReceiptResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: orderPath(ordersPath, order) + "/receipts",
		Signed: true, File: &file, Options: resolved,
	})
}
