package exchanger_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// sampleOrderInput supplies valid pricing for transport and response tests.
// Keep malformed pricing cases separate so they cannot hide wire regressions.
func sampleOrderInput() exchanger.OrderInput {
	return exchanger.OrderInput{
		QuoteInput: exchanger.QuoteInput{RouteID: 7, Amount: "10"},
	}
}

// TestQuoteSnapshotAndStableOrderReplay checks that a server-issued snapshot,
// exact decimal and dynamic fields survive creation and its explicit replay.
func TestQuoteSnapshotAndStableOrderReplay(t *testing.T) {
	const snapshot = `{  "version":"route-snapshot-v1","route_id":7,"hash":"opaque-hash","expiry_signature":"opaque-proof","generated_at":"2026-12-05T16:13:12.493000Z","expires_at":"2026-12-05T16:23:12.493000Z","fingerprint":{"generation":9007199254740993},"future":{"enabled":true}}`
	const amount = "0.43215678901234567890"
	const key = "sdk-order-0001"

	// attempt captures what reached the wire for one write, allowing the
	// test to compare the payload independently from the fresh nonce.
	type attempt struct {
		nonce string
		body  []byte
	}
	attempts := make(chan attempt, 2)
	var createCount atomic.Int32

	executor := fixtureClient(t, func(writer http.ResponseWriter, request *http.Request) {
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
			writeResult(t, writer, http.StatusCreated, `{"order":{"id":423,"public_id":"public-423",`+sampleOrderTerms+`}}`)
		default:
			t.Errorf("unexpected request path %q", request.URL.Path)
			writer.WriteHeader(http.StatusNotFound)
		}
	})

	quoteService := executor.Exchange
	service := executor.Exchange
	input := exchanger.QuoteInput{RouteID: 7, Amount: amount}
	quoted, err := quoteService.Quote(t.Context(), input)
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	if quoted.Data.Quote.Amounts.Give != amount || quoted.Data.Quote.Amounts.Receive != "4.3200" {
		t.Fatalf("unexpected decimal quote amounts: %+v", quoted.Data.Quote.Amounts)
	}
	if string(quoted.Data.Snapshot.Bytes()) != snapshot {
		t.Fatal("quote result changed the signed snapshot")
	}
	orderInput := exchanger.OrderInput{
		QuoteInput:     input,
		IncomeAccount:  "synthetic-give",
		OutcomeAccount: "synthetic-receive",
		UserFields:     exchanger.Fields{"receipt_file": json.RawMessage(`["field-token-1"]`)},
		Snapshot:       &quoted.Data.Snapshot,
	}
	for range 2 {
		result, err := service.Submit(t.Context(), orderInput, key)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		if result.Data.Order.ID != 423 || result.Data.Order.Status.Key != "waiting_for_new_provider" {
			t.Fatalf("order result lost its identity or opaque status: %+v", result.Data.Order)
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
	executor := fixtureClient(t, func(writer http.ResponseWriter, request *http.Request) {
		t.Errorf("unexpected request without an operation key: %s %s", request.Method, request.URL.Path)
		writer.WriteHeader(http.StatusInternalServerError)
	})
	service := executor.Exchange
	_, err := service.Submit(t.Context(), sampleOrderInput(), "")
	if !isInvalid(err) {
		t.Fatalf("create without key: %v", err)
	}
	receipt := exchanger.Upload{Filename: "test.pdf", Data: []byte("test")}
	_, err = executor.Payments.AttachReceipt(t.Context(), "order-1", receipt, "")
	if !isInvalid(err) {
		t.Fatalf("attach receipt without key: %v", err)
	}
}

// TestPreflightValidationErrors accepts a map of field errors and both
// documented empty representations. Empty results must yield a usable map.
func TestPreflightValidationErrors(t *testing.T) {
	cases := []struct {
		name      string
		result    string
		wantCount int
	}{
		{name: "field map", result: `{"income_account":["Required"]}`, wantCount: 1},
		{name: "empty object", result: `{}`},
		{name: "documented empty array", result: `[ ]`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var result exchanger.ExchangeOrderPreflight
			if err := json.Unmarshal([]byte(`{"validation_errors":`+test.result+`}`), &result); err != nil {
				t.Fatalf("decode validation map: %v", err)
			}
			if result.ValidationErrors == nil || len(result.ValidationErrors) != test.wantCount {
				t.Fatalf("validation errors = %v, want %d entries", result.ValidationErrors, test.wantCount)
			}
		})
	}
}

// TestSubmitJSONRetainsPersistedBytes checks durable replay of a JSON document
// that was originally prepared by another process.
func TestSubmitJSONRetainsPersistedBytes(t *testing.T) {
	body := json.RawMessage(" {\n  \"amount\":\"10.000\", \"route_id\":7\n}\n")
	executor := fixtureClient(t, func(writer http.ResponseWriter, request *http.Request) {
		wire, err := io.ReadAll(request.Body)
		if err != nil || !bytes.Equal(wire, body) {
			t.Error("preserved order body changed in transit")
		}
		if request.Header.Get("Idempotency-Key") != "sdk-order-0002" {
			t.Error("missing original operation key")
		}
		writeResult(t, writer, http.StatusCreated, `{"order":{"id":123,"public_id":"public-123",`+sampleOrderTerms+`}}`)
	})
	service := executor.Exchange
	if _, err := service.SubmitJSON(t.Context(), body, "sdk-order-0002"); err != nil {
		t.Fatalf("recover persisted order: %v", err)
	}
	if _, err := service.SubmitJSON(t.Context(), json.RawMessage(`[]`), "sdk-order-0002"); err == nil {
		t.Error("a request array must fail before transmission")
	}
}

// isInvalid identifies failures raised before the transport runs. The caller
// uses this distinction to keep protocol errors separate from input mistakes.
func isInvalid(err error) bool {
	var invalid *exchanger.ValidationError
	return errors.As(err, &invalid)
}

// TestQuoteBaseRateAvailability covers the two forms returned by the pricing
// service. A regular base rate omits the flag, while an independent city
// formula can explicitly report an unavailable base rate and still give a quote.
func TestQuoteBaseRateAvailability(t *testing.T) {
	for _, tc := range []struct {
		name      string
		baseRate  string
		available bool
	}{
		{"normal", `{"display":"1:2","value":"2.000","source":"direction","modes":[]}`, true},
		{"independent city", `{"available":false,"display":null,"value":null,"source":"direction","modes":[]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeResult(t, w, 200, `{"quote":{"route":{"id":7},"amounts":{"give":"10","receive":"20"},`+
					`"rate":{"value":"2"},"base_rate":`+tc.baseRate+`},"snapshot":{"route_id":7,"version":"v1",`+
					`"hash":"hash","expiry_signature":"proof","generated_at":"start","expires_at":"end"}}`)
			})
			reply, err := client.Exchange.Quote(t.Context(), exchanger.QuoteInput{DirectionID: 7, Amount: "10"})
			if err != nil {
				t.Fatal(err)
			}
			if reply.Data.Quote.BaseRate.Available != tc.available {
				t.Fatalf("base rate availability = %t, want %t", reply.Data.Quote.BaseRate.Available, tc.available)
			}
		})
	}
}

// TestSavedOrderRateModes exercises orders saved by Go and other SDKs.
// The server accepts integer and string rate selectors. Validation must
// preserve the representation that was signed on the original attempt.
func TestSavedOrderRateModes(t *testing.T) {
	for _, rate := range []string{`0`, `1`, `"0"`, `"1"`, `"fixed"`, `"floating"`, `null`} {
		t.Run(rate, func(t *testing.T) {
			body := json.RawMessage(`{ "route_id":7, "amount":"10.000", "type_rate":` + rate + ` }`)
			client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				wire, err := io.ReadAll(r.Body)
				if err != nil || !bytes.Equal(wire, body) {
					t.Error("rate selection changed during replay")
				}
				writeResult(t, w, 201, `{"order":{"id":123,"public_id":"sample",`+sampleOrderTerms+`}}`)
			})
			if _, err := client.Exchange.SubmitJSON(t.Context(), body, "saved-order-rate"); err != nil {
				t.Fatal(err)
			}
		})
	}
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid rate mode reached the server")
	})
	for _, rate := range []string{`2`, `true`, `""`, `"other"`} {
		body := json.RawMessage(`{"route_id":7,"amount":"10","type_rate":` + rate + `}`)
		if _, err := client.Exchange.SubmitJSON(t.Context(), body, "saved-order-rate"); !isInvalid(err) {
			t.Errorf("accepted invalid saved rate mode %s", rate)
		}
	}
	order := sampleOrderInput()
	order.TypeRate = "other"
	if _, err := order.JSON(); !isInvalid(err) {
		t.Error("accepted invalid typed rate mode")
	}
}
