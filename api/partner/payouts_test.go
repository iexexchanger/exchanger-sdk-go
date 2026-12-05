package partner

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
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
