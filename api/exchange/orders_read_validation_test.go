package exchange_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
)

// TestOrderReadsRejectIncompleteIdentity verifies that successful HTTP reads
// cannot turn an absent or incomplete order into a usable polling result.
func TestOrderReadsRejectIncompleteIdentity(t *testing.T) {
	operations := []struct {
		name   string
		result string
		call   func(context.Context, *exchange.OrdersClient) error
	}{
		{
			name: "get without identity", result: `{}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.Get(ctx, "public-123")
				return err
			},
		},
		{
			name: "owned without public ID", result: `{"id":123}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.Owned(ctx, "public-123")
				return err
			},
		},
		{
			name: "list with incomplete member", result: `[{"id":123,"public_id":"public-123"},{"id":124}]`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.List(ctx, nil)
				return err
			},
		},
		{
			name: "status without order", result: `{"status":{"key":"waiting"},"order":{}}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.Status(ctx, "public-123")
				return err
			},
		},
		{
			name: "status without state", result: `{"status":{},"order":{"id":123,"public_id":"public-123"}}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.Status(ctx, "public-123")
				return err
			},
		},
		{
			name: "summary without public ID", result: `{"order":{},"status":{"key":"waiting"}}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.StatusSummary(ctx, "public-123")
				return err
			},
		},
		{
			name: "summary without state", result: `{"order":{"public_id":"public-123"},"status":{}}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.StatusSummary(ctx, "public-123")
				return err
			},
		},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, operation.result)
			})
			err := operation.call(t.Context(), exchange.NewOrders(executor))
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid order result" ||
				protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "test-request" {
				t.Fatalf("error = %#v, want invalid order result with response metadata", err)
			}
		})
	}
}

// TestOrderReadsAllowValidIdentities keeps empty order lists and compact status
// summaries valid while rejecting malformed members in the preceding test.
func TestOrderReadsAllowValidIdentities(t *testing.T) {
	const fullOrder = `{"id":123,"public_id":"public-123"}`
	operations := []struct {
		name   string
		result string
		call   func(context.Context, *exchange.OrdersClient) error
	}{
		{
			name: "get", result: fullOrder,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.Get(ctx, "public-123")
				return err
			},
		},
		{
			name: "owned", result: fullOrder,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.Owned(ctx, "public-123")
				return err
			},
		},
		{
			name: "empty list", result: `[]`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.List(ctx, nil)
				return err
			},
		},
		{
			name: "nonempty list", result: `[` + fullOrder + `]`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.List(ctx, nil)
				return err
			},
		},
		{
			name: "status", result: `{"status":{"key":"waiting"},"order":` + fullOrder + `}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.Status(ctx, "public-123")
				return err
			},
		},
		{
			name: "summary", result: `{"order":{"public_id":"public-123"},"status":{"key":"waiting"}}`,
			call: func(ctx context.Context, orders *exchange.OrdersClient) error {
				_, err := orders.StatusSummary(ctx, "public-123")
				return err
			},
		},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, operation.result)
			})
			if err := operation.call(t.Context(), exchange.NewOrders(executor)); err != nil {
				t.Fatalf("valid order read failed: %v", err)
			}
		})
	}
}
