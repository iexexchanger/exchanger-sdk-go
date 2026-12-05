package partner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// TestPayoutRequestAmount checks omission and exact serialization of explicit amounts.
func TestPayoutRequestAmount(t *testing.T) {
	large := "123456789012345678901234567890.012345678901234567"
	cases := []struct {
		name   string
		amount *string
		want   string
	}{
		{name: "entire balance", want: `{"currency_id":7,"wallet":"example-wallet"}`},
		{
			name: "explicit amount", amount: &large,
			want: `{"currency_id":7,"wallet":"example-wallet","amount":"123456789012345678901234567890.012345678901234567"}`,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			input := PayoutRequest{CurrencyID: 7, Wallet: "example-wallet", Amount: test.amount}
			if err := input.validateAmount(); err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != test.want {
				t.Fatalf("request JSON = %s, want %s", data, test.want)
			}
		})
	}
}

// TestInvalidExplicitPayoutAmountIsRejected checks both operations before transport.
// Laravel may convert empty input into a null amount, which requests the full balance.
func TestInvalidExplicitPayoutAmountIsRejected(t *testing.T) {
	for _, amount := range []string{"", " ", "1e2", "1.", "-7", "0.1234567890123456789", "1234567890123456789012345678901"} {
		t.Run(amount, func(t *testing.T) {
			client := &Client{}
			input := PayoutRequest{CurrencyID: 7, Wallet: "example-wallet", Amount: &amount}
			_, previewError := client.PreviewPayout(context.Background(), input)
			_, createError := client.CreatePayout(context.Background(), input, "payout-example-01")
			for _, err := range []error{previewError, createError} {
				var inputError *api.RequestError
				if !errors.As(err, &inputError) {
					t.Fatalf("error = %v, want RequestError", err)
				}
			}
		})
	}
}

// TestCreatePayoutRejectsIncompleteResults checks the minimum durable receipt
// fields needed to recognize a completed withdrawal after a successful write.
func TestCreatePayoutRejectsIncompleteResults(t *testing.T) {
	cases := []struct {
		name   string
		result string
	}{
		{name: "missing payout", result: `{}`},
		{name: "missing identifier", result: `{"payout":{"status":"pending","amount":{"requested":"10","base":"10","base_currency":"USDT"}}}`},
		{name: "missing status", result: `{"payout":{"id":123,"amount":{"requested":"10","base":"10","base_currency":"USDT"}}}`},
		{name: "missing requested amount", result: `{"payout":{"id":123,"status":"pending","amount":{"base":"10","base_currency":"USDT"}}}`},
		{name: "missing base amount", result: `{"payout":{"id":123,"status":"pending","amount":{"requested":"10","base_currency":"USDT"}}}`},
		{name: "missing base currency", result: `{"payout":{"id":123,"status":"pending","amount":{"requested":"10","base":"10"}}}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusCreated)
				_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"payout-request","correlation_id":"payout-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, test.result)
				if err != nil {
					t.Errorf("write payout response: %v", err)
				}
			}))
			t.Cleanup(server.Close)
			origin, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client := New(httpclient.New(httpclient.Config{
				Origin: *origin, Token: "test-token", Secret: "test-secret", Timeout: 5 * time.Second,
			}))
			_, err = client.CreatePayout(t.Context(), PayoutRequest{CurrencyID: 7, Wallet: "example-wallet"}, "sdk-payout-invalid-result")
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid payout result" ||
				protocolError.Metadata.HTTPStatus != http.StatusCreated || protocolError.Metadata.RequestID != "payout-request" {
				t.Fatalf("error = %#v, want invalid payout result with response metadata", err)
			}
		})
	}
}
