package webhooks

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"
)

// deliveryFixture contains the exact bytes and headers produced by iEXExchanger's
// WebhookSigner for a synthetic order status transition.
type deliveryFixture struct {
	Secret  string            `json:"secret"`
	Now     int64             `json:"now"`
	Body    string            `json:"body"`
	Headers map[string]string `json:"headers"`
}

// loadFixture reads the language-independent signature vector and prepares its headers.
func loadFixture(t *testing.T) (deliveryFixture, http.Header) {
	t.Helper()
	data, err := os.ReadFile("testdata/delivery-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture deliveryFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	headers := make(http.Header, len(fixture.Headers))
	for name, value := range fixture.Headers {
		headers.Set(name, value)
	}
	return fixture, headers
}

// TestVerifyServerDelivery accepts the signed server bytes and exposes stable
// event data suitable for idempotent consumption.
func TestVerifyServerDelivery(t *testing.T) {
	fixture, headers := loadFixture(t)
	verifier, err := NewVerifier(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	event, err := verifier.VerifyAt(headers, []byte(fixture.Body), time.Unix(fixture.Now, 0))
	if err != nil {
		t.Fatal(err)
	}
	if event.ID != headers.Get("X-Webhook-Event-Id") || event.Type != "order.status_changed" ||
		event.PayloadVersion != "v2" || event.Data.Resource.ID == nil ||
		*event.Data.Resource.ID != "01a1ff69-1d03-7c35-aa9e-784a66d64f88" ||
		event.Data.FromStatus == nil || *event.Data.FromStatus != 2 ||
		event.Data.ToStatus == nil || *event.Data.ToStatus != 3 {
		t.Fatalf("unexpected validated event: %+v", event)
	}
}

// TestVerifierRejectsAmbiguousDelivery covers stale timestamps, modified bytes
// and attempts to represent a signed header more than once.
func TestVerifierRejectsAmbiguousDelivery(t *testing.T) {
	fixture, headers := loadFixture(t)
	verifier, err := NewVerifier(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(fixture.Now, 0)
	duplicate := headers.Clone()
	duplicate["x-webhook-nonce"] = duplicate.Values("X-Webhook-Nonce")

	tests := []struct {
		name    string
		headers http.Header
		body    string
		now     time.Time
	}{
		{"modified raw bytes", headers, fixture.Body + "\n", now},
		{"expired", headers, fixture.Body, now.Add(301 * time.Second)},
		{"future", headers, fixture.Body, now.Add(-301 * time.Second)},
		{"duplicate case-insensitive header", duplicate, fixture.Body, now},
	}

	for _, testcase := range tests {
		t.Run(testcase.name, func(t *testing.T) {
			if _, err := verifier.VerifyAt(testcase.headers, []byte(testcase.body), testcase.now); !errors.Is(err, ErrInvalidNotification) {
				t.Fatalf("expected invalid delivery, got %v", err)
			}
		})
	}
}

// TestCompactDataRejectsPrivateFields keeps the accepted notification shape
// aligned with the server's compact projection.
func TestCompactDataRejectsPrivateFields(t *testing.T) {
	for _, body := range []string{
		`{"resource":{"type":"order","id":"42"},"payment":{"amount":"12.34"}}`,
		`{"resource":{"type":"order"}}`,
		`{"resource":{"type":"order","id":"42"},"from_status":null}`,
		`{"resource":{"type":"order","id":"42"},"from_status":"2"}`,
	} {
		if _, ok := compactData(json.RawMessage(body)); ok {
			t.Fatalf("accepted an invalid compact payload: %s", body)
		}
	}
}
