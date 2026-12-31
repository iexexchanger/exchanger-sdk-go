package exchanger_test

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/webhook"
)

// TestNotificationVerifier verifies the shared server vector through the
// public client. A successful verification must not require an HTTP request
// or fall back to the REST secret when the subscription secret is missing.
func TestNotificationVerifier(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("verification invoked HTTP") })
	data, err := os.ReadFile("webhook/testdata/delivery-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var vector struct {
		Secret  string
		Headers map[string]string
		Body    string
		Now     int64
	}
	if err := json.Unmarshal(data, &vector); err != nil {
		t.Fatal(err)
	}
	headers := make(http.Header)
	for name, value := range vector.Headers {
		headers.Set(name, value)
	}
	verifier, err := client.Notifications.Verifier(vector.Secret, webhook.WithBodyLimit(len(vector.Body)))
	if err != nil {
		t.Fatal(err)
	}
	event, err := verifier.VerifyAt(headers, []byte(vector.Body), time.Unix(vector.Now, 0))
	if err != nil || event.ID != headers.Get("X-Webhook-Event-Id") {
		t.Fatal("client verifier failed to authenticate the original notification")
	}
	if _, err := client.Notifications.Verifier(""); err == nil {
		t.Fatal("missing webhook secret accepted")
	}
	if _, err := client.Notifications.Verifier(vector.Secret, webhook.WithBodyLimit(0)); err == nil {
		t.Fatal("invalid webhook option ignored")
	}
}
