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

// TestRoutesRejectInvalidMembers retains valid empty pages and disabled routes
// while rejecting entries that cannot be identified for follow-up requests.
func TestRoutesRejectInvalidMembers(t *testing.T) {
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "empty page", result: `[]`, valid: true},
		{name: "disabled route", result: `[{"id":7,"status":0,"is_enabled":false}]`, valid: true},
		{name: "empty member", result: `[{}]`},
		{name: "null member", result: `[null]`},
		{name: "zero route ID", result: `[{"id":0}]`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, test.result)
			})
			response, err := exchange.New(executor).Routes(t.Context(), nil)
			if test.valid {
				if err != nil || (test.name == "empty page" && len(response.Result) != 0) ||
					(test.name == "disabled route" && (len(response.Result) != 1 || response.Result[0].ID != 7 || response.Result[0].IsEnabled)) {
					t.Fatalf("valid route page = %#v, error = %v", response, err)
				}
				return
			}
			assertProtocolResult(t, err, "invalid routes result", http.StatusOK)
		})
	}
}

// TestPaymentSystemsRejectInvalidMembers accepts empty pages and zero-valued
// display settings while requiring the documented member identity and kind.
func TestPaymentSystemsRejectInvalidMembers(t *testing.T) {
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "empty page", result: `[]`, valid: true},
		{name: "minimal payment system", result: `[{"id":11,"type":"payment_system","name":"","precision":{"amount_decimal":0},"capabilities":{"can_give":false}}]`, valid: true},
		{name: "empty member", result: `[{}]`},
		{name: "missing type", result: `[{"id":11}]`},
		{name: "zero identifier", result: `[{"id":0,"type":"payment_system"}]`},
		{name: "wrong type", result: `[{"id":11,"type":"currency"}]`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, test.result)
			})
			response, err := exchange.New(executor).PaymentSystems(t.Context(), nil)
			if test.valid {
				if err != nil || (test.name == "empty page" && len(response.Result) != 0) ||
					(test.name == "minimal payment system" && (len(response.Result) != 1 || response.Result[0].ID != 11 || response.Result[0].Capabilities.CanGive)) {
					t.Fatalf("valid payment system page = %#v, error = %v", response, err)
				}
				return
			}
			assertProtocolResult(t, err, "invalid payment systems result", http.StatusOK)
		})
	}
}

// TestRouteCapabilitiesRejectIncompleteSuccess validates both endpoints while
// accepting empty action maps, empty fields, empty fee options and false flags.
func TestRouteCapabilitiesRejectIncompleteSuccess(t *testing.T) {
	valid := `{"capabilities":{"version":"route-capabilities-v1","route_id":7,"status":{"enabled":false},"actions":{},"amounts":{},"rate":{"selector_fees":{"mode":"single","options":[]}},"fields":[],"endpoints":{},"snapshot":` + validRouteSnapshot + `}}`
	operations := []struct {
		name string
		call func(context.Context, *exchange.Client) (api.Response[exchange.RouteCapabilitiesResult], error)
	}{
		{
			name: "by route ID",
			call: func(ctx context.Context, client *exchange.Client) (api.Response[exchange.RouteCapabilitiesResult], error) {
				return client.RouteCapabilities(ctx, 7)
			},
		},
		{
			name: "by currency IDs",
			call: func(ctx context.Context, client *exchange.Client) (api.Response[exchange.RouteCapabilitiesResult], error) {
				return client.RouteCapabilitiesByCurrencyIDs(ctx, 1, 2)
			},
		},
	}
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "empty optional collections and false flag", result: valid, valid: true},
		{name: "empty result", result: `{}`},
		{name: "empty matrix", result: `{"capabilities":{}}`},
		{name: "missing version", result: strings.Replace(valid, `"version":"route-capabilities-v1",`, ``, 1)},
		{name: "zero route ID", result: strings.Replace(valid, `"route_id":7`, `"route_id":0`, 1)},
		{name: "null status", result: strings.Replace(valid, `"status":{"enabled":false}`, `"status":null`, 1)},
		{name: "null actions", result: strings.Replace(valid, `"actions":{}`, `"actions":null`, 1)},
		{name: "null amounts", result: strings.Replace(valid, `"amounts":{}`, `"amounts":null`, 1)},
		{name: "missing rate", result: strings.Replace(valid, `"rate":{"selector_fees":{"mode":"single","options":[]}}`, `"rate":{}`, 1)},
		{name: "null fee options", result: strings.Replace(valid, `"options":[]`, `"options":null`, 1)},
		{name: "null fields", result: strings.Replace(valid, `"fields":[]`, `"fields":null`, 1)},
		{name: "null endpoints", result: strings.Replace(valid, `"endpoints":{}`, `"endpoints":null`, 1)},
		{name: "empty snapshot", result: strings.Replace(valid, validRouteSnapshot, `{}`, 1)},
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
						if err != nil || response.Result.Capabilities.RouteID != 7 ||
							response.Result.Capabilities.Actions == nil || response.Result.Capabilities.Fields == nil ||
							response.Result.Capabilities.Rate.SelectorFees.Options == nil {
							t.Fatalf("valid capabilities = %#v, error = %v", response, err)
						}
						return
					}
					assertProtocolResult(t, err, "invalid route capabilities result", http.StatusOK)
				})
			}
		})
	}
}

// TestUploadFieldFileRejectsMissingToken verifies the one-time upload result
// keeps both values needed to attach the file to a later order.
func TestUploadFieldFileRejectsMissingToken(t *testing.T) {
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "valid empty file metadata", result: `{"file":{"token":"opaque-token","public_id":"public-file","name":"","extension":"","mime_type":"","size_bytes":0,"expires_at":"2026-12-05T16:23:12Z"}}`, valid: true},
		{name: "empty result", result: `{}`},
		{name: "empty file", result: `{"file":{}}`},
		{name: "missing token", result: `{"file":{"public_id":"public-file"}}`},
		{name: "missing public ID", result: `{"file":{"token":"opaque-token"}}`},
		{name: "missing size", result: `{"file":{"token":"opaque-token","public_id":"public-file","name":"","extension":"","mime_type":"","expires_at":"2026-12-05T16:23:12Z"}}`},
		{name: "null expiry", result: `{"file":{"token":"opaque-token","public_id":"public-file","name":"","extension":"","mime_type":"","size_bytes":0,"expires_at":null}}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusCreated, test.result)
			})
			file := api.Upload{Filename: "field.png", ContentType: "image/png", Content: []byte("synthetic-file")}
			response, err := exchange.New(executor).UploadFieldFile(t.Context(), 7, exchange.FieldGroupUser, 11, file)
			if test.valid {
				if err != nil || response.Result.File.Token != "opaque-token" || response.Result.File.SizeBytes != 0 {
					t.Fatalf("valid field upload = %#v, error = %v", response, err)
				}
				return
			}
			assertProtocolResult(t, err, "invalid field upload result", http.StatusCreated)
		})
	}
}

// assertProtocolResult checks that a malformed success retains the HTTP status
// and tracing identity needed to diagnose the server response.
func assertProtocolResult(t *testing.T, err error, reason string, status int) {
	t.Helper()
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != reason || protocolError.Metadata.HTTPStatus != status ||
		protocolError.Metadata.RequestID != "test-request" {
		t.Fatalf("error = %#v, want %s with HTTP metadata", err, reason)
	}
}
