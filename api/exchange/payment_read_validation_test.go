package exchange_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
)

// TestPaymentStatusRejectsIncompleteSuccess ensures a successful response
// identifies its order and includes the state fields used for payment polling.
func TestPaymentStatusRejectsIncompleteSuccess(t *testing.T) {
	const valid = `{"order":{"public_id":"public-123","tracking_id":null},"payment":{"checking":false,"provider_confirmed":false,"provider_confirmed_at":null,"current_status":null,"timeline":[],"timeline_truncated":false}}`
	cases := []struct {
		name      string
		result    string
		wantError bool
	}{
		{name: "empty result", result: `{}`, wantError: true},
		{name: "missing order identity", result: strings.Replace(valid, `"public_id":"public-123"`, `"public_id":""`, 1), wantError: true},
		{name: "missing payment", result: `{"order":{"public_id":"public-123"}}`, wantError: true},
		{name: "empty payment", result: `{"order":{"public_id":"public-123"},"payment":{}}`, wantError: true},
		{name: "missing checking", result: strings.Replace(valid, `"checking":false,`, "", 1), wantError: true},
		{name: "null confirmation", result: strings.Replace(valid, `"provider_confirmed":false`, `"provider_confirmed":null`, 1), wantError: true},
		{name: "missing nullable timestamp", result: strings.Replace(valid, `"provider_confirmed_at":null,`, "", 1), wantError: true},
		{name: "missing current status", result: strings.Replace(valid, `"current_status":null,`, "", 1), wantError: true},
		{name: "missing timeline", result: strings.Replace(valid, `"timeline":[],`, "", 1), wantError: true},
		{name: "null timeline", result: strings.Replace(valid, `"timeline":[]`, `"timeline":null`, 1), wantError: true},
		{name: "missing timeline flag", result: strings.Replace(valid, `,"timeline_truncated":false`, "", 1), wantError: true},
		{name: "unconfirmed payment with empty timeline", result: valid},
	}

	for _, testcase := range cases {
		t.Run(testcase.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, testcase.result)
			})
			response, err := exchange.NewOrders(executor).PaymentStatus(t.Context(), "public-123")
			if !testcase.wantError {
				if err != nil || response.Result.Order.PublicID != "public-123" ||
					response.Result.Payment.Checking || response.Result.Payment.ProviderConfirmed ||
					len(response.Result.Payment.Timeline) != 0 {
					t.Fatalf("valid pending payment status = %#v, error = %v", response.Result, err)
				}
				return
			}
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid payment status result" ||
				protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "test-request" {
				t.Fatalf("payment status error = %#v, want protocol error with response metadata", err)
			}
		})
	}
}

// TestPaymentInstructionsRejectIncompleteSuccess checks both reads and
// preparation without requiring optional details or a historical tracking ID.
func TestPaymentInstructionsRejectIncompleteSuccess(t *testing.T) {
	const valid = `{"payment_instructions":{"tracking_id":"","status":"pending","mode":"none","payment_expires_at":null,"amount":"0","currency":null,"network":null,"details":null}}`
	cases := []struct {
		name      string
		result    string
		wantError bool
	}{
		{name: "empty result", result: `{}`, wantError: true},
		{name: "empty instructions", result: `{"payment_instructions":{}}`, wantError: true},
		{name: "missing tracking ID", result: strings.Replace(valid, `"tracking_id":"",`, "", 1), wantError: true},
		{name: "null tracking ID", result: strings.Replace(valid, `"tracking_id":""`, `"tracking_id":null`, 1), wantError: true},
		{name: "missing status", result: strings.Replace(valid, `"status":"pending",`, "", 1), wantError: true},
		{name: "missing mode", result: strings.Replace(valid, `"mode":"none",`, "", 1), wantError: true},
		{name: "missing amount", result: strings.Replace(valid, `"amount":"0",`, "", 1), wantError: true},
		{name: "pending with no details", result: valid},
	}
	operations := []struct {
		name string
		call func(context.Context, *exchange.OrdersClient) (api.Response[exchange.PaymentInstructionsResult], error)
	}{
		{name: "read", call: func(ctx context.Context, client *exchange.OrdersClient) (api.Response[exchange.PaymentInstructionsResult], error) {
			return client.PaymentInstructions(ctx, "public-123")
		}},
		{name: "prepare", call: func(ctx context.Context, client *exchange.OrdersClient) (api.Response[exchange.PaymentInstructionsResult], error) {
			return client.PreparePayment(ctx, "public-123")
		}},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			for _, testcase := range cases {
				t.Run(testcase.name, func(t *testing.T) {
					executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
						writeResult(t, writer, http.StatusOK, testcase.result)
					})
					response, err := operation.call(t.Context(), exchange.NewOrders(executor))
					if !testcase.wantError {
						if err != nil || response.Result.PaymentInstructions.Status != "pending" ||
							response.Result.PaymentInstructions.Mode != "none" ||
							response.Result.PaymentInstructions.Amount != "0" ||
							response.Result.PaymentInstructions.Details != nil {
							t.Fatalf("valid pending instructions = %#v, error = %v", response.Result, err)
						}
						return
					}
					protocolError, ok := errors.AsType[*api.ProtocolError](err)
					if !ok || protocolError.Reason != "invalid payment instructions result" ||
						protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "test-request" {
						t.Fatalf("payment instructions error = %#v, want protocol error with response metadata", err)
					}
				})
			}
		})
	}
}
