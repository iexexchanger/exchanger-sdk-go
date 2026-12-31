package exchanger_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestPaymentConfirmationTimestamp checks the recorded provider event independently
// of the nullable progress status. Only calendar-valid dates with an explicit zone
// can establish confirmation, and the accepted wire spelling must survive decoding.
func TestPaymentConfirmationTimestamp(t *testing.T) {
	for _, tc := range []struct {
		name      string
		timestamp string
		valid     bool
	}{
		{"utc", "2026-07-15T18:30:00Z", true},
		{"offset", "2026-07-15T18:30:00.123456+04:00", true},
		{"empty", "", false},
		{"missing zone", "2026-07-15T18:30:00", false},
		{"impossible date", "2026-02-29T18:30:00Z", false},
		{"invalid offset", "2026-07-15T18:30:00+24:00", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
				writeResult(t, w, http.StatusOK, fmt.Sprintf(`{
					"order":{"public_id":"order","tracking_id":null},
					"payment":{"checking":false,"provider_confirmed":true,"provider_confirmed_at":%q,
					"current_status":null,"timeline":[],"timeline_truncated":false}
				}`, tc.timestamp))
			})
			reply, err := client.Payments.Status(t.Context(), "order")
			if tc.valid {
				if err != nil {
					t.Fatal(err)
				}
				payment := reply.Data.Payment
				if !payment.ProviderConfirmed || payment.ProviderConfirmedAt == nil || *payment.ProviderConfirmedAt != tc.timestamp {
					t.Fatal("the provider confirmation did not retain its original timestamp")
				}
				return
			}
			var protocol *exchanger.ProtocolError
			if reply != nil || !errors.As(err, &protocol) || protocol.Meta.RequestID != "contract" {
				t.Fatal("invalid provider confirmation accepted or request trace lost")
			}
		})
	}
}
