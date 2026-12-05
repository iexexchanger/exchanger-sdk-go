package exchange_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// TestQuoteSnapshotAndStableOrderReplay checks that a server-issued snapshot,
// exact decimal and dynamic fields survive creation and its explicit replay.
func TestQuoteSnapshotAndStableOrderReplay(t *testing.T) {
	const snapshot = `{"version":"route-snapshot-v1","route_id":7,"hash":"opaque-hash","expiry_signature":"opaque-proof","generated_at":"2026-12-05T16:13:12.493000Z","expires_at":"2026-12-05T16:23:12.493000Z","fingerprint":{"generation":9007199254740993},"future":{"enabled":true}}`
	const amount = "0.43215678901234567890"
	const key = "sdk-order-0001"

	type attempt struct {
		nonce string
		body  []byte
	}
	attempts := make(chan attempt, 2)
	var createCount atomic.Int32

	executor := testExecutor(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			t.Errorf("HTTP method = %s, want POST", request.Method)
		}
		switch request.URL.Path {
		case "/api/v3/private/exchange/quotes":
			writeResult(t, writer, http.StatusOK, fmt.Sprintf(`{"quote":{"route":{"id":7},"amounts":{"give":%q,"receive":"4.3200"},"rate":{"value":"10"}},"snapshot":%s}`, amount, snapshot))
		case "/api/v3/private/exchange/orders":
			raw, err := io.ReadAll(request.Body)
			if err != nil {
				t.Errorf("read order request: %v", err)
			}
			attempts <- attempt{nonce: request.Header.Get("X-Api-Nonce"), body: raw}
			if request.Header.Get("Idempotency-Key") != key {
				t.Error("order request lost its caller-owned idempotency key")
			}
			if createCount.Add(1) > 1 {
				writer.Header().Set("Idempotency-Replayed", "true")
			}
			writeResult(t, writer, http.StatusCreated, `{"order":{"id":423,"public_id":"public-423","status":{"key":"waiting_for_new_provider"}}}`)
		default:
			t.Errorf("unexpected request path %q", request.URL.Path)
			writer.WriteHeader(http.StatusNotFound)
		}
	})

	exchangeClient := exchange.New(executor)
	orders := exchange.NewOrders(executor)
	input := exchange.QuoteRequest{RouteID: 7, Amount: amount}
	quoted, err := exchangeClient.Quote(t.Context(), input)
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	if quoted.Result.Quote.Amounts.Give != amount || quoted.Result.Quote.Amounts.Receive != "4.3200" {
		t.Fatalf("unexpected decimal quote amounts: %+v", quoted.Result.Quote.Amounts)
	}
	if string(quoted.Result.Snapshot) != snapshot {
		t.Fatal("quote result changed the signed snapshot")
	}
	orderInput := exchange.OrderRequest{
		QuoteRequest:  input,
		FromRequisite: "synthetic-give",
		ToRequisite:   "synthetic-receive",
		UserFields:    map[string]any{"receipt_file": []string{"field-token-1"}},
		Snapshot:      quoted.Result.Snapshot,
	}
	for range 2 {
		result, err := orders.Create(t.Context(), orderInput, key)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if result.Result.Order.ID != 423 || result.Result.Order.Status.Key != "waiting_for_new_provider" {
			t.Fatalf("order result lost its identity or opaque status: %+v", result.Result.Order)
		}
	}
	if len(attempts) != 2 {
		t.Fatalf("sent %d create requests, want 2", len(attempts))
	}
	first, replay := <-attempts, <-attempts
	if !bytes.Equal(first.body, replay.body) || first.nonce == "" || first.nonce == replay.nonce {
		t.Fatal("explicit replay must keep the JSON body and sign with a fresh nonce")
	}
	var body struct {
		Amount   string              `json:"amount"`
		Snapshot json.RawMessage     `json:"snapshot"`
		Fields   map[string][]string `json:"user_fields"`
	}
	if err := json.Unmarshal(first.body, &body); err != nil {
		t.Fatalf("decode order request: %v", err)
	}
	if body.Amount != amount || string(body.Snapshot) != snapshot || len(body.Fields["receipt_file"]) != 1 ||
		body.Fields["receipt_file"][0] != "field-token-1" {
		t.Fatal("order request changed the amount, signed snapshot or dynamic field")
	}
}

// TestOrderAndReceiptRequireExplicitKeys checks that recovery-sensitive writes
// fail locally when the caller omitted the operation key.
func TestOrderAndReceiptRequireExplicitKeys(t *testing.T) {
	executor := testExecutor(t, func(writer http.ResponseWriter, request *http.Request) {
		t.Errorf("unexpected request without an operation key: %s %s", request.Method, request.URL.Path)
		writer.WriteHeader(http.StatusInternalServerError)
	})
	orders := exchange.NewOrders(executor)
	_, err := orders.Create(t.Context(), exchange.OrderRequest{}, "")
	if !errors.Is(err, api.ErrIdempotencyKeyRequired) {
		t.Fatalf("create without key: %v", err)
	}
	_, err = orders.AttachReceipt(t.Context(), "order-1", api.Upload{Filename: "test.pdf", Content: []byte("test")}, "")
	if !errors.Is(err, api.ErrIdempotencyKeyRequired) {
		t.Fatalf("attach receipt without key: %v", err)
	}
}

// testExecutor creates an isolated HTTP executor with synthetic credentials.
func testExecutor(t *testing.T, handler http.HandlerFunc) *httpclient.Executor {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse test origin: %v", err)
	}
	return httpclient.New(httpclient.Config{
		Origin:  *origin,
		Token:   "test-token",
		Secret:  "test-secret",
		Timeout: 5 * time.Second,
	})
}

// writeResult sends a standard Exchanger success envelope around the given resource.
func writeResult(t *testing.T, writer http.ResponseWriter, status int, result string) {
	t.Helper()
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"test-request","correlation_id":"test-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("write test HTTP envelope: %v", err)
	}
}

// TestPreflightValidationErrors covers both map forms returned by installations.
func TestPreflightValidationErrors(t *testing.T) {
	cases := []struct {
		name      string
		result    string
		wantCount int
	}{
		{name: "field map", result: `{"from_requisite":["Required"]}`, wantCount: 1},
		{name: "empty object", result: `{}`},
		{name: "historical empty array", result: `[ ]`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var result exchange.Preflight
			if err := json.Unmarshal([]byte(`{"validation_errors":`+test.result+`}`), &result); err != nil {
				t.Fatalf("decode validation map: %v", err)
			}
			if result.ValidationErrors == nil || len(result.ValidationErrors) != test.wantCount {
				t.Fatalf("validation errors = %v, want %d entries", result.ValidationErrors, test.wantCount)
			}
		})
	}
}

// TestCreateRawRetainsPersistedBytes checks durable replay of a JSON document
// that was originally prepared by another process.
func TestCreateRawRetainsPersistedBytes(t *testing.T) {
	body := json.RawMessage(" {\n  \"amount\":\"10.000\", \"route_id\":7\n}\n")
	executor := testExecutor(t, func(writer http.ResponseWriter, request *http.Request) {
		wire, err := io.ReadAll(request.Body)
		if err != nil || !bytes.Equal(wire, body) {
			t.Error("preserved order body changed in transit")
		}
		if request.Header.Get("Idempotency-Key") != "sdk-order-0002" {
			t.Error("missing original operation key")
		}
		writeResult(t, writer, http.StatusCreated, `{"order":{"id":123,"public_id":"public-123"}}`)
	})
	orders := exchange.NewOrders(executor)
	if _, err := orders.CreateRaw(t.Context(), body, "sdk-order-0002"); err != nil {
		t.Fatalf("recover persisted order: %v", err)
	}
	if _, err := orders.CreateRaw(t.Context(), json.RawMessage(`[]`), "sdk-order-0002"); err == nil {
		t.Error("a request array must fail before transmission")
	}
}

// TestOrderMutationsRejectIncompleteResults ensures a successful HTTP status
// never turns an order mutation without a recoverable identity into success.
func TestOrderMutationsRejectIncompleteResults(t *testing.T) {
	operations := []struct {
		name string
		call func(context.Context, *exchange.OrdersClient) (api.Response[exchange.OrderResult], error)
	}{
		{
			name: "create",
			call: func(ctx context.Context, orders *exchange.OrdersClient) (api.Response[exchange.OrderResult], error) {
				return orders.Create(ctx, exchange.OrderRequest{}, "sdk-order-invalid-result")
			},
		},
		{
			name: "confirm",
			call: func(ctx context.Context, orders *exchange.OrdersClient) (api.Response[exchange.OrderResult], error) {
				return orders.Confirm(ctx, "public-123", exchange.ConfirmRequest{Type: exchange.ConfirmPaid})
			},
		},
		{
			name: "cancel",
			call: func(ctx context.Context, orders *exchange.OrdersClient) (api.Response[exchange.OrderResult], error) {
				return orders.Cancel(ctx, "public-123")
			},
		},
		{
			name: "cancel by DELETE",
			call: func(ctx context.Context, orders *exchange.OrdersClient) (api.Response[exchange.OrderResult], error) {
				return orders.CancelByDelete(ctx, "public-123")
			},
		},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			for _, result := range []string{`{}`, `{"order":{}}`, `{"order":{"id":123}}`, `{"order":{"public_id":"public-123"}}`} {
				t.Run(result, func(t *testing.T) {
					executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
						writeResult(t, writer, http.StatusOK, result)
					})
					_, err := operation.call(t.Context(), exchange.NewOrders(executor))
					protocolError, ok := errors.AsType[*api.ProtocolError](err)
					if !ok || protocolError.Reason != "invalid order result" ||
						protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "test-request" {
						t.Fatalf("error = %#v, want invalid order result with response metadata", err)
					}
				})
			}
		})
	}
}
