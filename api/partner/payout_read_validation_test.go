package partner

import (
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

const validPayoutBalance = `{"available":"0","currency":"USD","minimum_payout":"0","can_request":false,"precision":0}`
const validPayoutPreview = `{"preview":{"amount":{"requested":"10","base":"10","base_currency":"USD"},"currency":{"id":7,"code":"USDT","payment":null,"designation":null},"fees":{"percent":"0","fixed":"0"},"precision":0,"confirmation_required":false,"calculated_at":"2026-12-05T16:13:12Z"}}`
const validPartnerStatistics = `{"balance":{"available":"0","hold":"0","currency":""},"statistics":{"exchanges":{"total_bonus":"0","avg_bonus":"0"},"payouts":{"paid_amount":"0","pending_amount":"0"},"ledger":{"referral_total_earned":"0","referral_total_withdrawn":"0","total_earned":"0","total_withdrawn":"0"}}}`

// TestPayoutMethodsRejectsIncompleteSuccess protects callers from treating an
// absent balance or a malformed available method as usable payout terms.
func TestPayoutMethodsRejectsIncompleteSuccess(t *testing.T) {
	cases := []struct {
		name   string
		result string
	}{
		{name: "empty result", result: `{}`},
		{name: "missing balance", result: `{"methods":[]}`},
		{name: "missing available amount", result: `{"balance":{"currency":"USD","minimum_payout":"0"},"methods":[]}`},
		{name: "missing method array", result: `{"balance":` + validPayoutBalance + `}`},
		{name: "null method array", result: `{"balance":` + validPayoutBalance + `,"methods":null}`},
		{name: "malformed method", result: `{"balance":` + validPayoutBalance + `,"methods":[{"currency_id":7}]}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			client := payoutReadClient(t, test.result)
			_, err := client.PayoutMethods(t.Context())
			assertPayoutReadProtocolError(t, err, "invalid payout methods result")
		})
	}

	client := payoutReadClient(t, `{"balance":`+validPayoutBalance+`,"methods":[],"confirmation_required":false}`)
	response, err := client.PayoutMethods(t.Context())
	if err != nil || response.Result.Methods == nil || response.Result.Balance.Available != "0" {
		t.Fatalf("valid zero balance and empty method list rejected: response=%#v, error=%v", response, err)
	}

	// The server intentionally returns an empty currency code when its system
	// balance currency has not been configured yet.
	client = payoutReadClient(t, `{"balance":{"available":"0","currency":"","minimum_payout":"0","can_request":false,"precision":0},"methods":[]}`)
	if _, err := client.PayoutMethods(t.Context()); err != nil {
		t.Fatalf("empty currency fallback rejected: %v", err)
	}
}

// TestPreviewPayoutRejectsIncompleteSuccess protects exact payout amounts and
// fees while accepting a valid zero fee quote.
func TestPreviewPayoutRejectsIncompleteSuccess(t *testing.T) {
	cases := []struct {
		name   string
		result string
	}{
		{name: "empty result", result: `{}`},
		{name: "missing requested amount", result: `{"preview":{"amount":{"base":"10","base_currency":"USD"},"currency":{"id":7,"code":"USDT"},"fees":{"percent":"0","fixed":"0"},"calculated_at":"2026-12-05T16:13:12Z"}}`},
		{name: "missing currency identity", result: `{"preview":{"amount":{"requested":"10","base":"10","base_currency":"USD"},"currency":{"code":"USDT"},"fees":{"percent":"0","fixed":"0"},"calculated_at":"2026-12-05T16:13:12Z"}}`},
		{name: "missing fixed fee", result: `{"preview":{"amount":{"requested":"10","base":"10","base_currency":"USD"},"currency":{"id":7,"code":"USDT"},"fees":{"percent":"0"},"calculated_at":"2026-12-05T16:13:12Z"}}`},
		{name: "missing calculation time", result: `{"preview":{"amount":{"requested":"10","base":"10","base_currency":"USD"},"currency":{"id":7,"code":"USDT"},"fees":{"percent":"0","fixed":"0"}}}`},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			client := payoutReadClient(t, test.result)
			_, err := client.PreviewPayout(t.Context(), PayoutRequest{CurrencyID: 7, Wallet: "example-wallet"})
			assertPayoutReadProtocolError(t, err, "invalid payout preview result")
		})
	}

	client := payoutReadClient(t, validPayoutPreview)
	response, err := client.PreviewPayout(t.Context(), PayoutRequest{CurrencyID: 7, Wallet: "example-wallet"})
	if err != nil || response.Result.Preview.Fees.Fixed != "0" {
		t.Fatalf("valid zero-fee preview rejected: response=%#v, error=%v", response, err)
	}
}

// TestPayoutReadRejectsIncompleteSuccess requires the stored payout identity
// and amounts while preserving a historical record without a base currency.
func TestPayoutReadRejectsIncompleteSuccess(t *testing.T) {
	for _, result := range []string{
		`{}`,
		`{"payout":{"status":"paid","amount":{"requested":"10","base":"10"}}}`,
		`{"payout":{"id":9,"amount":{"requested":"10","base":"10"}}}`,
		`{"payout":{"id":9,"status":"paid","amount":{"base":"10"}}}`,
	} {
		t.Run(result, func(t *testing.T) {
			client := payoutReadClient(t, result)
			_, err := client.Payout(t.Context(), 9)
			assertPayoutReadProtocolError(t, err, "invalid payout result")
		})
	}

	client := payoutReadClient(t, `{"payout":{"id":9,"status":"paid","amount":{"requested":"10","base":"10","base_currency":""}},"confirmation_required":false}`)
	response, err := client.Payout(t.Context(), 9)
	if err != nil || response.Result.Payout.ID != 9 {
		t.Fatalf("historical payout rejected: response=%#v, error=%v", response, err)
	}
}

// TestPartnerStatisticsRejectsIncompleteSuccess requires exact balance and
// aggregate money fields but permits a documented empty currency fallback.
func TestPartnerStatisticsRejectsIncompleteSuccess(t *testing.T) {
	for _, result := range []string{
		`{}`,
		`{"balance":{},"statistics":{}}`,
		`{"balance":{"available":"0","hold":"0","currency":""},"statistics":{}}`,
	} {
		t.Run(result, func(t *testing.T) {
			client := payoutReadClient(t, result)
			_, err := client.Statistics(t.Context())
			assertPayoutReadProtocolError(t, err, "invalid partner statistics result")
		})
	}

	client := payoutReadClient(t, validPartnerStatistics)
	response, err := client.Statistics(t.Context())
	if err != nil || response.Result.Balance.Available != "0" {
		t.Fatalf("valid zero-value statistics rejected: response=%#v, error=%v", response, err)
	}
}

// TestPartnerProfileRejectsIncompleteSuccess protects the signed partner
// identity and its exact money fields from a malformed success envelope.
func TestPartnerProfileRejectsIncompleteSuccess(t *testing.T) {
	client := payoutReadClient(t, `{}`)
	_, err := client.Profile(t.Context())
	assertPayoutReadProtocolError(t, err, "invalid partner profile result")

	client = payoutReadClient(t, `{"partner":{"id":8},"balance":{"available":"0","hold":"0","currency":""},"statistics":{"exchanges":{"total_bonus":"0","avg_bonus":"0"},"payouts":{"paid_amount":"0","pending_amount":"0"},"ledger":{"referral_total_earned":"0","referral_total_withdrawn":"0","total_earned":"0","total_withdrawn":"0"}}}`)
	response, err := client.Profile(t.Context())
	if err != nil || response.Result.Partner.ID != 8 {
		t.Fatalf("valid partner profile rejected: response=%#v, error=%v", response, err)
	}
}

// payoutReadClient serves one synthetic success result through the normal
// signed HTTP executor so response decoding and metadata are exercised.
func payoutReadClient(t *testing.T, result string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		if _, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"partner-read-request","correlation_id":"partner-read-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result); err != nil {
			t.Errorf("write partner test response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return New(httpclient.New(httpclient.Config{
		Origin: *origin, Token: "synthetic-read-token", Secret: "synthetic-read-secret", Timeout: 5 * time.Second,
	}))
}

// assertPayoutReadProtocolError verifies that malformed successes retain the
// HTTP request identifier for diagnosis and safe caller recovery.
func assertPayoutReadProtocolError(t *testing.T, err error, reason string) {
	t.Helper()
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != reason ||
		protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "partner-read-request" {
		t.Fatalf("error = %#v, want %s with HTTP metadata", err, reason)
	}
}
