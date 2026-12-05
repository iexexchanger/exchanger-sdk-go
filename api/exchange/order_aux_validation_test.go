package exchange_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
)

// TestOrderStatusesRejectIncompleteSuccess checks both dictionary endpoints
// while accepting an empty dictionary and an unknown key with no localized name.
func TestOrderStatusesRejectIncompleteSuccess(t *testing.T) {
	const unknownStatus = `{"statuses":[{"id":99,"key":"custom_99","name":"","is_final":false,"is_payment_flow":false,"is_problem":false,"color":null,"class":null,"allows_operator_actions":false,"sorting":0}]}`
	cases := []struct {
		name      string
		result    string
		wantError bool
	}{
		{name: "missing dictionary", result: `{}`, wantError: true},
		{name: "null dictionary", result: `{"statuses":null}`, wantError: true},
		{name: "missing status ID", result: `{"statuses":[{"key":"custom_99"}]}`, wantError: true},
		{name: "missing status key", result: `{"statuses":[{"id":99}]}`, wantError: true},
		{name: "empty dictionary", result: `{"statuses":[]}`},
		{name: "unknown status with empty localized name", result: unknownStatus},
	}
	operations := []struct {
		name string
		call func(context.Context, *exchange.OrdersClient) (api.Response[exchange.OrderStatuses], error)
	}{
		{name: "public", call: func(ctx context.Context, client *exchange.OrdersClient) (api.Response[exchange.OrderStatuses], error) {
			return client.PublicStatuses(ctx)
		}},
		{name: "signed", call: func(ctx context.Context, client *exchange.OrdersClient) (api.Response[exchange.OrderStatuses], error) {
			return client.Statuses(ctx)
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
					if testcase.wantError {
						assertOrderAuxProtocolError(t, err, "invalid order statuses result")
						return
					}
					if err != nil || response.Result.Statuses == nil {
						t.Fatalf("valid status dictionary = %#v, error = %v", response.Result, err)
					}
				})
			}
		})
	}
}

// TestPreflightRejectsIncompleteSuccess retains a declined preflight while
// rejecting a missing quote, operation contract, checks or signed snapshot.
func TestPreflightRejectsIncompleteSuccess(t *testing.T) {
	const snapshot = `{"version":"route-snapshot-v1","route_id":7,"hash":"opaque-hash","expiry_signature":"opaque-proof","generated_at":"2026-12-05T16:13:12Z","expires_at":"2026-12-05T16:23:12Z"}`
	valid := fmt.Sprintf(`{"preflight":{"allowed":false,"can_create_order":false,"checks":{"local":"failed","external":"deferred"},"missing_fields":[],"validation_errors":{},"validation_issues":[],"quote":{"route":{"id":7},"amounts":{"give":"10","receive":"20"},"rate":{"value":"2"},"selector_fees":{}},"operation_contract":{"version":"operation-contract-v1","route":{"id":7},"snapshot":%s},"requirements":{},"snapshot":%s}}`, snapshot, snapshot)
	cases := []struct {
		name      string
		result    string
		wantError bool
	}{
		{name: "empty result", result: `{}`, wantError: true},
		{name: "empty preflight", result: `{"preflight":{}}`, wantError: true},
		{name: "missing checks", result: strings.Replace(valid, `"checks":{"local":"failed","external":"deferred"},`, "", 1), wantError: true},
		{name: "missing quote route", result: strings.Replace(valid, `"route":{"id":7},"amounts"`, `"route":{},"amounts"`, 1), wantError: true},
		{name: "missing quote amount", result: strings.Replace(valid, `"give":"10"`, `"give":""`, 1), wantError: true},
		{name: "missing operation contract", result: strings.Replace(valid, `"version":"operation-contract-v1"`, `"version":""`, 1), wantError: true},
		{name: "missing signed snapshot", result: strings.Replace(valid, `,"snapshot":`+snapshot+`}}`, `}}`, 1), wantError: true},
		{name: "declined but complete", result: valid},
	}

	for _, testcase := range cases {
		t.Run(testcase.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, testcase.result)
			})
			response, err := exchange.NewOrders(executor).Preflight(t.Context(), exchange.OrderRequest{})
			if testcase.wantError {
				assertOrderAuxProtocolError(t, err, "invalid preflight result")
				return
			}
			if err != nil || response.Result.Preflight.Allowed || response.Result.Preflight.CanCreateOrder ||
				response.Result.Preflight.Quote.Route.ID != 7 {
				t.Fatalf("declined preflight = %#v, error = %v", response.Result, err)
			}
		})
	}
}

// TestOrderActionsRejectIncompleteSuccess accepts a valid empty action map
// and transition list while requiring a usable status projection.
func TestOrderActionsRejectIncompleteSuccess(t *testing.T) {
	const valid = `{"actions":{"status":{"id":99,"key":"custom_99"},"allowed_actions":{},"transitions":[],"requirements":{}}}`
	cases := []struct {
		name      string
		result    string
		wantError bool
	}{
		{name: "empty result", result: `{}`, wantError: true},
		{name: "missing status", result: strings.Replace(valid, `"status":{"id":99,"key":"custom_99"},`, "", 1), wantError: true},
		{name: "status without key", result: strings.Replace(valid, `"key":"custom_99"`, `"key":""`, 1), wantError: true},
		{name: "missing actions map", result: strings.Replace(valid, `"allowed_actions":{},`, "", 1), wantError: true},
		{name: "null actions map", result: strings.Replace(valid, `"allowed_actions":{}`, `"allowed_actions":null`, 1), wantError: true},
		{name: "missing transitions", result: strings.Replace(valid, `"transitions":[],`, "", 1), wantError: true},
		{name: "empty actions and transitions", result: valid},
	}

	for _, testcase := range cases {
		t.Run(testcase.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, testcase.result)
			})
			response, err := exchange.NewOrders(executor).Actions(t.Context(), "public-123")
			if testcase.wantError {
				assertOrderAuxProtocolError(t, err, "invalid order actions result")
				return
			}
			if err != nil || len(response.Result.Actions.AllowedActions) != 0 ||
				len(response.Result.Actions.Transitions) != 0 {
				t.Fatalf("valid empty actions = %#v, error = %v", response.Result, err)
			}
		})
	}
}

// assertOrderAuxProtocolError checks the reason and tracing context retained
// when a malformed successful response is rejected locally.
func assertOrderAuxProtocolError(t *testing.T, err error, reason string) {
	t.Helper()
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != reason || protocolError.Metadata.HTTPStatus != http.StatusOK ||
		protocolError.Metadata.RequestID != "test-request" {
		t.Fatalf("error = %#v, want %s with response metadata", err, reason)
	}
}
