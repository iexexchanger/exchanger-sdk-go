package exchanger_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestSubscriptionDiagnostics covers formatting, structured logging and
// JSON encoding at each level of a fresh webhook receipt. The secret and
// receiver URL should be available only by deliberately reading the fields.
func TestSubscriptionDiagnostics(t *testing.T) {
	const marker = "SYNTHETIC_CREDENTIAL"
	const destination = "https://receiver.example.test/notify?token=" + marker
	const receipt = `{"endpoint":{"id":"ep","events":[],"status":"active","payload_version":"v2",` +
		`"signing_algorithm":"hmac-sha256-v2","url":"` + destination + `","secret":"` + marker + `"}}`
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { writeResult(t, w, 200, receipt) })
	result, err := client.Subscriptions.RotateSecret(t.Context(), "ep")
	if err != nil {
		t.Fatal(err)
	}
	if result.Raw != nil || result.Data.Endpoint.Secret != marker || result.Data.Endpoint.URL != destination {
		t.Fatal("receiver credentials were lost or retained in duplicate")
	}
	for _, value := range []any{result, result.Data, result.Data.Endpoint, &result.Data.Endpoint} {
		checkPrivateValue(t, value, marker, false)
	}
	read, err := client.Subscriptions.Get(t.Context(), "ep")
	if err != nil || read.Raw != nil || read.Data.Endpoint.URL != destination {
		t.Fatal("subscription read lost its URL or retained the unredacted envelope")
	}
	checkPrivateValue(t, read.Data.Endpoint, marker, false)
}

// TestRequestDiagnostics ensures that private filters and write data cannot
// appear in logs. The original body must still contain all user-supplied
// values when deliberately serialized for transport.
func TestRequestDiagnostics(t *testing.T) {
	const marker = "SYNTHETIC_REQUEST_FIELD"
	for _, value := range []any{
		exchanger.Options{IdempotencyKey: marker},
		exchanger.OrderQuery{Email: marker},
		exchanger.VerificationQuery{Order: marker},
		exchanger.Upload{Filename: marker, Data: []byte(marker)},
		exchanger.Window{Cursor: marker},
	} {
		checkPrivateValue(t, value, marker, false)
	}
	for _, value := range []any{
		exchanger.OrderInput{IncomeAccount: marker},
		exchanger.QuoteInput{PromoCode: marker},
		exchanger.PayoutInput{Wallet: marker},
		exchanger.CardInput{CardNumber: marker},
		exchanger.VerificationInput{Card: &exchanger.CardInput{CardNumber: marker}},
		exchanger.SubscriptionInput{URL: marker},
		exchanger.SubscriptionUpdate{URL: marker},
		exchanger.IdentityInput{Fields: exchanger.Fields{"customer": json.RawMessage(`"` + marker + `"`)}},
		exchanger.TestEventInput{Payload: json.RawMessage(`{"token":"` + marker + `"}`)},
		exchanger.UploadInput{ResourceID: new(marker)},
		exchanger.ReviewInput{Text: marker},
		exchanger.Handover{Address: marker},
	} {
		checkPrivateValue(t, value, marker, true)
	}
}

// checkPrivateValue tests diagnostic channels independently of wire
// serialization. Errors name only the type, keeping the sentinel private.
func checkPrivateValue(t *testing.T, value any, marker string, body bool) {
	t.Helper()
	for _, verb := range []string{"%s", "%+v", "%#v", "%q", "%x", "%d"} {
		rendered := fmt.Sprintf(verb, value)
		if strings.Contains(rendered, marker) || !strings.Contains(rendered, "[redacted]") {
			t.Errorf("%T omitted diagnostic redaction for %s", value, verb)
		}
	}
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	logger.Info("diagnostic", "field", value)
	if strings.Contains(output.String(), marker) || !strings.Contains(output.String(), "[redacted]") {
		t.Errorf("structured log for %T was not redacted", value)
	}
	raw, err := json.Marshal(value)
	if err != nil || bytes.Contains(raw, []byte(marker)) != body {
		t.Errorf("unexpected JSON visibility for %T", value)
	}
}
