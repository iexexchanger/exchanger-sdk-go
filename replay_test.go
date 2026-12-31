package exchanger_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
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
			writeResult(t, writer, http.StatusOK, fmt.Sprintf(`{"quote":{"selector_fees":{"mode":"single","options":[]},"route":{"id":7},"amounts":{"give":%q,"receive":"4.3200"},"rate":{"value":"10","modes":{}}},"snapshot":%s}`, amount, snapshot))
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
	body := json.RawMessage(` {
		"amount":"10.000", "from":"USD", "to_currency_id":7,
		"handover":null, "outcome_amount":null,
		"selected_fees":[{"id":8},{"id":9,"scope":"individual"}],
		"user_fields":{"email":"buyer@example.test","Amount":3,"custom":{"selector_fees":[]}},
		"direction_fields":{"from_requisite":"dynamic","receive_amount":"custom"}
	}
	`)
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

// TestSavedOrderFieldNames prevents a saved alias or misspelling from changing
// the validated terms when the original bytes reach the API. Even alongside
// the canonical amount, extra top-level keys must fail before transmission.
func TestSavedOrderFieldNames(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("unrecognized order field reached the HTTP transport")
	})
	for _, key := range []string{
		"direction_id", "income_payment_system", "outcome_payment_system", "from_code", "to_code",
		"income_amount", "receive_amount", "from_requisite", "to_requisite", "email",
		"selected_fee_type", "selector_fees", "checkbox_fees", "income_code",
		"Amount", "ROUTE_ID", "Type_Rate", "additional_extension",
	} {
		body := json.RawMessage(fmt.Sprintf(`{"route_id":7,"amount":"10",%q:null}`, key))
		if _, err := client.Exchange.SubmitJSON(t.Context(), body, "saved-order-test"); !isInvalid(err) {
			t.Errorf("accepted unexpected top-level order field %q", key)
		}
	}
}

// TestSavedOrderSelectors distinguishes absent fields from explicit nulls,
// empty strings and zero IDs. A typed selector cannot preserve that difference
// after decoding, yet every supplied key remains part of the signed JSON.
func TestSavedOrderSelectors(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("ambiguous saved selector reached the transport")
	})
	for index, fields := range []string{
		`"route_id":7,"from":"USD","to":"BTC"`,
		`"route_id":0,"from":"USD","to":"BTC"`,
		`"route_id":null,"from":"USD","to":"BTC"`,
		`"from":"USD","from_currency_id":1,"to":"BTC"`,
		`"from":"USD","to":"BTC","to_currency_id":1`,
		`"from":"USD","from_currency_id":null,"to":"BTC"`,
		`"from":"USD","to":"BTC","to_currency_id":0`,
		`"route_id":7,"from":""`, `"route_id":7,"to":null`,
		`"route_id":7,"from_currency_id":0`, `"route_id":7,"to_currency_id":null`,
		`"route_id":7,"selected_fees":null`,
		`"route_id":7,"outcome_amount":""`,
		`"route_id":7,"outcome_amount":"0"`,
		`"route_id":7,"outcome_amount":1.2`,
		`"route_id":7,"handover":{}`,
		`"route_id":7,"selected_fees":[{"id":1,"scope":null}]`,
		`"route_id":7,"selected_fees":[{"id":1,"scope":""}]`,
		`"route_id":7,"selected_fees":[{"ID":1}]`,
		`"route_id":7,"selected_fees":[{"id":1,"Scope":"common"}]`,
		`"route_id":7,"selected_fees":[{"id":1,"scope":"common","price":"0"}]`,
		`"route_id":7,"handover":{"method":"office","office_id":5,"address":""}`,
		`"route_id":7,"handover":{"method":"office","office_id":0}`,
		`"route_id":7,"handover":{"method":"office","Office_ID":1}`,
		`"route_id":7,"handover":{"method":"agreement","office_id":null}`,
		`"route_id":7,"handover":{"method":"courier","address":"   "}`,
		`"route_id":7,"handover":{"method":"courier","address":"ok","price":0}`,
		`"route_id":7,"handover":{"method":"ship"}`,
		`"route_id":7,"handover":{"method":"courier","address":"` + strings.Repeat("界", 1001) + `"}`,
	} {
		body := json.RawMessage(`{"amount":"10",` + fields + `}`)
		if _, err := client.Exchange.SubmitJSON(t.Context(), body, "saved-order-selector"); !isInvalid(err) {
			t.Errorf("accepted invalid saved order case %d", index)
		}
	}
}

// TestHandoverChoices keeps cash pickup details and courier addresses separate.
// The same combinations must work for typed orders and their exact saved bytes.
func TestHandoverChoices(t *testing.T) {
	for _, choice := range []exchanger.Handover{
		{Method: "office", OfficeID: 9, Address: "unexpected"},
		{Method: "courier", Address: " "},
		{Method: "courier", Address: strings.Repeat("界", 1001)},
		{Method: "agreement", OfficeID: 4},
		{Method: "office"},
	} {
		input := sampleOrderInput()
		input.Handover = &choice
		if _, err := input.JSON(); !isInvalid(err) {
			t.Error("invalid typed cash handover was accepted")
		}
	}
	for _, choice := range []exchanger.Handover{
		{Method: "office", OfficeID: 9}, {Method: "courier", Address: "sample"}, {Method: "agreement"},
		{Method: "courier", Address: strings.Repeat("界", 1000)},
	} {
		input := sampleOrderInput()
		input.Handover = &choice
		saved, err := input.JSON()
		if err != nil {
			t.Fatal(err)
		}
		client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			wire, err := io.ReadAll(r.Body)
			if err != nil || !bytes.Equal(wire, saved) {
				t.Error("saved handover changed in transmission")
			}
			writeResult(t, w, 201, `{"order":{"id":123,"public_id":"sample",`+sampleOrderTerms+`}}`)
		})
		if _, err := client.Exchange.SubmitJSON(t.Context(), saved, "saved-handover"); err != nil {
			t.Fatal(err)
		}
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
		available *bool
	}{
		{"normal", `{"display":"1:2","value":"2.000","source":"direction","modes":{}}`, nil},
		{"explicit", `{"available":true,"value":"2.000","modes":{}}`, new(true)},
		{"independent city", `{"available":false,"display":null,"value":null,"source":"direction","modes":{}}`, new(false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeResult(t, w, 200, `{"quote":{"selector_fees":{"mode":"single","options":[]},"route":{"id":7},"amounts":{"give":"10","receive":"20"},`+
					`"rate":{"value":"2","modes":{}},"base_rate":`+tc.baseRate+`},"snapshot":{"route_id":7,"version":"v1",`+
					`"hash":"hash","expiry_signature":"proof","generated_at":"start","expires_at":"end"}}`)
			})
			reply, err := client.Exchange.Quote(t.Context(), exchanger.QuoteInput{RouteID: 7, Amount: "10"})
			if err != nil {
				t.Fatal(err)
			}
			if reply.Data.Quote.BaseRate.Modes == nil || reply.Data.Quote.Rate.Modes == nil {
				t.Fatal("empty mode objects must decode as allocated maps")
			}
			available := reply.Data.Quote.BaseRate.Available
			if (available == nil) != (tc.available == nil) || (available != nil && *available != *tc.available) {
				t.Fatal("base rate availability must retain the original flag or its absence")
			}
		})
	}
}

// TestSavedOrderRateModes exercises orders saved by Go and other SDKs.
// The client sends valid mode names and explicit nulls byte for byte.
// Numeric codes are invalid in both new requests and stored JSON.
func TestSavedOrderRateModes(t *testing.T) {
	for _, rate := range []string{`"fixed"`, `"floating"`, `"fi\u0078ed"`, `null`} {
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
	for _, rate := range []string{`0`, `1`, `"0"`, `"1"`, `2`, `true`, `""`, `"other"`} {
		body := json.RawMessage(`{"route_id":7,"amount":"10","type_rate":` + rate + `}`)
		if _, err := client.Exchange.SubmitJSON(t.Context(), body, "saved-order-rate"); !isInvalid(err) {
			t.Errorf("accepted invalid saved rate mode %s", rate)
		}
	}
	for _, mode := range []string{"0", "1", "other", "Fixed", " floating"} {
		order := sampleOrderInput()
		order.TypeRate = mode
		if _, err := order.JSON(); !isInvalid(err) {
			t.Errorf("accepted invalid typed rate mode %q", mode)
		}
		if _, err := client.Exchange.Quote(t.Context(), order.QuoteInput); !isInvalid(err) {
			t.Errorf("accepted invalid quote rate mode %q", mode)
		}
	}
}
