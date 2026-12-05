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

const validRouteSnapshot = `{"version":"route-snapshot-v1","route_id":7,"hash":"opaque-hash","expiry_signature":"opaque-proof","generated_at":"2026-12-05T16:13:12Z","expires_at":"2026-12-05T16:23:12Z"}`

// TestRouteRejectsIncompleteSuccess prevents an empty successful route lookup
// from presenting a zero-value route to the caller.
func TestRouteRejectsIncompleteSuccess(t *testing.T) {
	for _, test := range []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "valid route", result: `{"id":7}`, valid: true},
		{name: "empty result", result: `{}`},
		{name: "zero identifier", result: `{"id":0}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, test.result)
			})
			response, err := exchange.New(executor).Route(t.Context(), 7)
			if test.valid {
				if err != nil || response.Result.ID != 7 {
					t.Fatalf("valid route = %#v, error = %v", response, err)
				}
				return
			}
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid route result" ||
				protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "test-request" {
				t.Fatalf("error = %#v, want invalid route result with metadata", err)
			}
		})
	}
}

// TestQuoteRejectsIncompleteSuccess checks the fields needed to use a quote
// safely in preflight or order creation, while preserving HTTP error metadata.
func TestQuoteRejectsIncompleteSuccess(t *testing.T) {
	valid := `{"quote":{"route":{"id":7},"amounts":{"give":"10","receive":"20"},"rate":{"value":"2"}},"snapshot":` + validRouteSnapshot + `}`
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "valid quote", result: valid, valid: true},
		{name: "empty result", result: `{}`},
		{name: "missing route identity", result: strings.Replace(valid, `"route":{"id":7}`, `"route":{}`, 1)},
		{name: "missing give amount", result: strings.Replace(valid, `"give":"10",`, ``, 1)},
		{name: "missing receive amount", result: strings.Replace(valid, `,"receive":"20"`, ``, 1)},
		{name: "missing rate value", result: strings.Replace(valid, `"rate":{"value":"2"}`, `"rate":{}`, 1)},
		{name: "missing snapshot", result: strings.Replace(valid, `,"snapshot":`+validRouteSnapshot, ``, 1)},
		{name: "empty snapshot", result: strings.Replace(valid, validRouteSnapshot, `{}`, 1)},
		{name: "mismatched snapshot route", result: strings.Replace(valid, `"route_id":7`, `"route_id":8`, 1)},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, test.result)
			})
			response, err := exchange.New(executor).Quote(t.Context(), exchange.QuoteRequest{RouteID: 7, Amount: "10"})
			if test.valid {
				if err != nil || response.Result.Quote.Route.ID != 7 || string(response.Result.Snapshot) != validRouteSnapshot {
					t.Fatalf("valid quote = %#v, error = %v", response, err)
				}
				return
			}
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid quote result" ||
				protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "test-request" {
				t.Fatalf("error = %#v, want invalid quote result with metadata", err)
			}
		})
	}
}

// TestRouteDetailsRejectIncompleteSuccess checks every route-detail entry point
// against the route identity and opaque snapshot required for follow-up calls.
func TestRouteDetailsRejectIncompleteSuccess(t *testing.T) {
	valid := `{"route":{"id":7},"snapshot":` + validRouteSnapshot + `}`
	operations := []struct {
		name string
		call func(context.Context, *exchange.Client) (api.Response[exchange.RouteDetail], error)
	}{
		{
			name: "by route ID",
			call: func(ctx context.Context, client *exchange.Client) (api.Response[exchange.RouteDetail], error) {
				return client.RouteDetails(ctx, 7)
			},
		},
		{
			name: "by query pair",
			call: func(ctx context.Context, client *exchange.Client) (api.Response[exchange.RouteDetail], error) {
				return client.RouteDetailsByPair(ctx, api.Query{"from_currency_id": 1, "to_currency_id": 2})
			},
		},
		{
			name: "by currency IDs",
			call: func(ctx context.Context, client *exchange.Client) (api.Response[exchange.RouteDetail], error) {
				return client.RouteDetailsByCurrencyIDs(ctx, 1, 2)
			},
		},
	}
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "valid detail", result: valid, valid: true},
		{name: "empty result", result: `{}`},
		{name: "missing route identity", result: strings.Replace(valid, `"route":{"id":7}`, `"route":{}`, 1)},
		{name: "missing snapshot", result: strings.Replace(valid, `,"snapshot":`+validRouteSnapshot, ``, 1)},
		{name: "empty snapshot", result: strings.Replace(valid, validRouteSnapshot, `{}`, 1)},
		{name: "mismatched snapshot route", result: strings.Replace(valid, `"route_id":7`, `"route_id":8`, 1)},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			for _, test := range cases {
				t.Run(test.name, func(t *testing.T) {
					executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
						writeResult(t, writer, http.StatusOK, test.result)
					})
					response, err := operation.call(t.Context(), exchange.New(executor))
					if test.valid {
						if err != nil || response.Result.Route.ID != 7 || string(response.Result.Snapshot) != validRouteSnapshot {
							t.Fatalf("valid route detail = %#v, error = %v", response, err)
						}
						return
					}
					protocolError, ok := errors.AsType[*api.ProtocolError](err)
					if !ok || protocolError.Reason != "invalid route detail result" ||
						protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "test-request" {
						t.Fatalf("error = %#v, want invalid route detail with metadata", err)
					}
				})
			}
		})
	}
}
