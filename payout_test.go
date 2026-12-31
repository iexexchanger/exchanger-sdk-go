package exchanger_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestPayoutReplay keeps all 30 whole and 18 fractional digits and the
// original JSON whitespace. The second attempt uses the same key and bytes
// while the response retains a previously unseen payout state.
func TestPayoutReplay(t *testing.T) {
	const amount = "123456789012345678901234567890.012345678901234567"
	const key = "fixture-payout-123"
	input := exchanger.PayoutInput{CurrencyID: 7, Wallet: "fixture-wallet", Amount: new(amount)}
	body, err := input.JSON()
	if err != nil || string(body) != `{"currency_id":7,"wallet":"fixture-wallet","amount":"`+amount+`"}` {
		t.Fatal("explicit payout amount changed")
	}
	saved := append([]byte(" \n"), body...)
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil || !bytes.Equal(raw, saved) || r.Header.Get("Idempotency-Key") != key {
			t.Error("payout replay lost the original key or bytes")
		}
		const result = `{"payout":{"id":1,"status":"awaiting_review","amount":{"requested":"` + amount +
			`","base":"10","base_currency":"XTS"}},"confirmation_required":false,"replayed":true}`
		writeResult(t, w, 201, result)
	})
	for range 2 {
		result, err := client.Payouts.RequestJSON(t.Context(), saved, key)
		if err != nil {
			t.Fatal(err)
		}
		payout := result.Data.Payout
		if payout.Amount.Requested != amount || payout.Status != "awaiting_review" || !result.Data.Replayed {
			t.Fatal("incomplete payout receipt")
		}
	}
	input.Amount = nil
	body, err = input.JSON()
	if err != nil || string(body) != `{"currency_id":7,"wallet":"fixture-wallet"}` {
		t.Fatal("full payout must omit the amount field")
	}
}

// TestPayoutValidation rejects ambiguous full-balance withdrawals, including
// names accepted by case-insensitive decoders but ignored by an API server.
// Invalid amounts must never reach the transport on either write path.
func TestPayoutValidation(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid payout reached HTTP") })
	ctx := t.Context()
	const key = "fixture-payout-123"
	for _, amount := range []string{
		"", " ", "0", "0.0", "1e2", "1.", "-7",
		"0.1234567890123456789", "1234567890123456789012345678901",
	} {
		input := exchanger.PayoutInput{CurrencyID: 7, Wallet: "fixture-wallet", Amount: &amount}
		_, encoded := input.JSON()
		_, preview := client.Payouts.Preview(ctx, input)
		_, submit := client.Payouts.Request(ctx, input, key)
		if !isInvalid(encoded) || !isInvalid(preview) || !isInvalid(submit) {
			t.Fatalf("accepted invalid amount %q", amount)
		}
	}
	for _, body := range []string{
		`{"currency_id":7,"wallet":"wallet","Amount":"10"}`,
		`{"currency_id":7,"wallet":"wallet","amout":"10"}`,
		`{"currency_id":7,"wallet":"wallet","amount":"10","amount":""}`,
		`{"currency_id":7,"wallet":"wallet","amount":"10","Wallet":"other"}`,
		`{"currency_id":7,"wallet":"wallet","amount":"0.1234567890123456789"}`,
	} {
		if _, err := client.Payouts.RequestJSON(ctx, json.RawMessage(body), key); !isInvalid(err) {
			t.Fatal("invalid replay accepted")
		}
	}
	input := exchanger.PayoutInput{CurrencyID: 7, Wallet: "fixture-wallet"}
	if _, err := client.Payouts.Request(ctx, input, ""); !isInvalid(err) {
		t.Fatal("missing payout key accepted")
	}
}

// TestFullPayoutReplay retains both supported spellings for a deliberate
// full withdrawal, including an explicit null saved by another API client.
func TestFullPayoutReplay(t *testing.T) {
	for _, body := range []string{
		`{"currency_id":7,"wallet":"wallet"}`,
		`{ "currency_id":7,"wallet":"wallet","amount":null }`,
	} {
		client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			wire, err := io.ReadAll(r.Body)
			if err != nil || string(wire) != body {
				t.Error("the original full withdrawal bytes must be retained")
			}
			writeResult(t, w, 201, `{"payout":{"id":1,"status":"pending","currency":null,"wallet":null,"created_at":null,`+
				`"amount":{"requested":"10","base":"10","base_currency":"XTS"}},"confirmation_required":false,"replayed":false}`)
		})
		if _, err := client.Payouts.RequestJSON(t.Context(), json.RawMessage(body), "full-withdrawal"); err != nil {
			t.Fatal(err)
		}
	}
}

// TestPayoutReceiptCurrency binds both submission paths to the requested
// destination. A historical receipt may have lost its currency relation.
// An existing relation must identify the original currency even on replay.
func TestPayoutReceiptCurrency(t *testing.T) {
	const key = "receipt-currency-1"
	input := exchanger.PayoutInput{CurrencyID: 7, Wallet: "wallet", Amount: new("10.00")}
	saved := json.RawMessage(`{ "wallet":"wallet", "currency_id":7, "amount":"10.00" }`)
	for _, tc := range []struct {
		name     string
		currency string
		valid    bool
	}{
		{"matching", `{"id":7}`, true},
		{"historical", `null`, true},
		{"mismatched", `{"id":8}`, false},
		{"incomplete", `{}`, false},
	} {
		for _, path := range []string{"typed", "saved"} {
			t.Run(tc.name+"/"+path, func(t *testing.T) {
				client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
					wire, err := io.ReadAll(r.Body)
					if err != nil || (path == "saved" && !bytes.Equal(wire, saved)) {
						t.Error("payout inspection changed the saved bytes")
					}
					writeResult(t, w, 201, `{"payout":{"id":1,"status":"pending","currency":`+tc.currency+
						`,"wallet":null,"created_at":null,"amount":{"requested":"10","base":"10","base_currency":"XTS"}},`+
						`"confirmation_required":false,"replayed":false}`)
				})
				var reply *exchanger.Result[exchanger.PayoutReceipt]
				var err error
				if path == "saved" {
					reply, err = client.Payouts.RequestJSON(t.Context(), saved, key)
				} else {
					reply, err = client.Payouts.Request(t.Context(), input, key)
				}
				if tc.valid {
					if err != nil || reply == nil {
						t.Fatalf("valid payout receipt rejected: %v", err)
					}
					return
				}
				var protocol *exchanger.ProtocolError
				if reply != nil || !errors.As(err, &protocol) || protocol.Meta.RequestID != "contract" || protocol.Meta.HTTPStatus != 201 {
					t.Fatalf("bad currency accepted or trace lost: %v", err)
				}
			})
		}
	}
}
