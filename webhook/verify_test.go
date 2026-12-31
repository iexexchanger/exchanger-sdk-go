package webhook_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/webhook"
)

// delivery carries an unmodified cross-language v2 fixture signed by the
// server. The test clock is fixed so the fixture cannot age out of use.
type delivery struct {
	Secret  string
	Now     int64
	Body    string
	Headers map[string]string
}

// loadDelivery reads a fresh copy of the signed vector for each test
// and materializes a header map that callers can safely modify.
func loadDelivery(t *testing.T) (delivery, http.Header) {
	t.Helper()
	data, err := os.ReadFile("testdata/delivery-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture delivery
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	headers := make(http.Header)
	for name, value := range fixture.Headers {
		headers.Set(name, value)
	}
	return fixture, headers
}

// TestServerDelivery checks the actual signature, the public typed
// transition fields and the inclusive timestamp and body boundaries.
func TestServerDelivery(t *testing.T) {
	fixture, headers := loadDelivery(t)
	body := []byte(fixture.Body)
	verifier, err := webhook.New(fixture.Secret, webhook.WithBodyLimit(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, delta := range []int64{-300, 0, 300} {
		event, err := verifier.VerifyAt(headers, body, time.Unix(fixture.Now+delta, 0))
		if err != nil {
			t.Fatal(err)
		}
		if event.ID != headers.Get("X-Webhook-Event-Id") || event.Type != "order.status_changed" ||
			event.PayloadVersion != "v2" || event.Data.Resource.ID == nil ||
			*event.Data.Resource.ID != "01a1ff69-1d03-7c35-aa9e-784a66d64f88" ||
			event.Data.FromStatus == nil || *event.Data.FromStatus != 2 ||
			event.Data.ToStatus == nil || *event.Data.ToStatus != 3 || event.Attempt != 2 {
			t.Fatal("verified event did not preserve its signed fields")
		}
	}
	if _, err := webhook.New(fixture.Secret, webhook.WithBodyLimit(0)); err == nil {
		t.Fatal("accepted zero limit")
	}
	for _, verb := range []string{"%v", "%#v", "%d", "%q"} {
		if strings.Contains(fmt.Sprintf(verb, verifier), fixture.Secret) {
			t.Fatal("verifier exposed a secret")
		}
	}
}

// TestDeliveryRejection exercises validation before body decoding, including
// repeated fields supplied under different case variants by middleware.
func TestDeliveryRejection(t *testing.T) {
	fixture, headers := loadDelivery(t)
	verifier, err := webhook.New(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(fixture.Body)
	clock := time.Unix(fixture.Now, 0)
	reject := func(headers http.Header, data []byte, now time.Time) {
		t.Helper()
		if _, err := verifier.VerifyAt(headers, data, now); !errors.Is(err, webhook.ErrInvalidDelivery) {
			t.Fatalf("untrusted event accepted or unexpected error %v", err)
		}
	}
	reject(headers, append(body, '\n'), clock)
	reject(headers, body, clock.Add(301*time.Second))
	reject(headers, body, clock.Add(-301*time.Second))
	for _, change := range []func(http.Header){
		func(h http.Header) { h["x-webhook-nonce"] = h.Values("X-Webhook-Nonce") },
		func(h http.Header) { h.Add("X-Webhook-Attempt", "2") },
		func(h http.Header) { h.Set("X-Webhook-Attempt", "3") },
		func(h http.Header) { h.Set("X-Webhook-Signature-Version", "v1") },
		func(h http.Header) { h.Set("X-Padding", strings.Repeat("x", 8193)) },
		func(h http.Header) { h["X-Padding"] = make([]string, 256) },
		func(h http.Header) { h.Set(strings.Repeat("x", 300), "value") },
		func(h http.Header) {
			h["X-Padding"] = strings.Split(strings.Repeat(strings.Repeat("p", 8192)+",", 8), ",")
		},
	} {
		duplicate := headers.Clone()
		change(duplicate)
		reject(duplicate, body, clock)
	}
	verifier, err = webhook.New(fixture.Secret, webhook.WithBodyLimit(len(body)-1))
	if err != nil {
		t.Fatal(err)
	}
	reject(headers, body, clock)
}

// TestAuthenticatedPayload verifies the decoder separately from byte
// authentication by re-signing each deliberately changed fixture.
func TestAuthenticatedPayload(t *testing.T) {
	fixture, headers := loadDelivery(t)
	verifier, err := webhook.New(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		original    string
		replacement string
		valid       bool
	}{
		{`"from_status":2`, `"from_status":2.0`, true},
		{`"from_status":2`, `"from_status":9.007199254740991e15`, true},
		{`"from_status":2`, `"from_status":0e9999999999999999999`, true},
		{`"from_status":2`, `"from_status":2.0000000000000001`, false},
		{`"from_status":2`, `"from_status":9007199254740992`, false},
		{`"from_status":2`, `"from_status":null`, false},
		{`"from_status":2`, `"from_status":"2"`, false},
		{`"resource":`, `"private":{},"resource":`, false},
		{`"resource":`, `"resource":{},"resource":`, false},
		{`"order.status_changed"`, `"other"`, false},
		{`"payload_version":"v2"`, `"payload_version":"v1"`, false},
		{`"payload_version":"v2"`, `"payload_version":"v2","test":false`, false},
		{`"payload_version":"v2"`, `"payload_version":"v2","extension":{"id":1}`, true},
		{`"created_at":"2026-11-21T18:45:00.000000Z"`, `"created_at":null`, false},
		{`2026-11-21T18:45:00.000000Z`, `2026-11-21T18:45:00+24:00`, false},
	} {
		body := []byte(strings.Replace(fixture.Body, test.original, test.replacement, 1))
		if string(body) == fixture.Body {
			t.Fatal("fixture replacement missing")
		}
		signDelivery(headers, body, fixture.Secret)
		_, err := verifier.VerifyAt(headers, body, time.Unix(fixture.Now, 0))
		if (err == nil) != test.valid {
			t.Errorf("mutation %q: %v", test.replacement, err)
		}
	}
}

// TestEventTypeList rejects a combined header even when the sender used
// the same comma-separated string in the body and in the signed tuple.
func TestEventTypeList(t *testing.T) {
	fixture, headers := loadDelivery(t)
	verifier, err := webhook.New(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	kind := "order.status_changed,api.test"
	body := []byte(strings.Replace(fixture.Body, headers.Get("X-Webhook-Event-Type"), kind, 1))
	headers.Set("X-Webhook-Event-Type", kind)
	signDelivery(headers, body, fixture.Secret)
	if _, err := verifier.VerifyAt(headers, body, time.Unix(fixture.Now, 0)); !errors.Is(err, webhook.ErrInvalidDelivery) {
		t.Errorf("expected a single event type, got %v", err)
	}
}

// signDelivery recalculates a fixture's authentication header after a
// deliberate change. It uses only public wire values and the fixture secret.
func signDelivery(headers http.Header, body []byte, secret string) {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "webhook-v2\n%s\n%s\n%s\n%s\n%s\n%x",
		headers.Get("X-Webhook-Event-Id"), headers.Get("X-Webhook-Event-Type"),
		headers.Get("X-Webhook-Timestamp"), headers.Get("X-Webhook-Attempt"), headers.Get("X-Webhook-Nonce"), sha256.Sum256(body))
	headers.Set("X-Webhook-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
}

// TestSampleEvent verifies the normal handler entry point against a fresh
// synthetic test delivery with an explicitly nullable resource identifier.
func TestSampleEvent(t *testing.T) {
	fixture, headers := loadDelivery(t)
	headers.Set("X-Webhook-Event-Type", "api.test")
	headers.Set("X-Webhook-Timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	body := []byte(fmt.Sprintf(`{
		"id":%q,"type":"api.test","test":true,"sample_of":"order.payment_received",
		"payload_version":"v2","created_at":"2026-11-21T18:45:00Z","request_id":"req","correlation_id":"corr",
		"data":{"resource":{"type":"api_test","id":null}}
	}`, headers.Get("X-Webhook-Event-Id")))
	signDelivery(headers, body, fixture.Secret)
	verifier, err := webhook.New(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	event, err := verifier.Verify(headers, body)
	if err != nil || !event.Test || event.SampleOf != "order.payment_received" || event.Data.Resource.ID != nil || event.SignedAt.IsZero() {
		t.Fatalf("sample event mismatch: %v", err)
	}
	wrong, err := webhook.New("different-synthetic-secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wrong.Verify(headers, body); !errors.Is(err, webhook.ErrInvalidDelivery) {
		t.Error("accepted a different endpoint secret")
	}
	if _, err := webhook.New("  "); err == nil {
		t.Error("accepted a blank secret")
	}
}

// TestWebhookHeaderBoundaries accepts legitimate unrelated headers through
// the aggregate byte limit and rejects a single additional byte.
func TestWebhookHeaderBoundaries(t *testing.T) {
	fixture, headers := loadDelivery(t)
	verifier, err := webhook.New(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Unix(fixture.Now, 0)
	headers.Set("123", "unrelated")
	for index := range 7 {
		headers.Set("X-Padding-"+strconv.Itoa(index), strings.Repeat("x", 8192))
	}
	const finalName = "X-Padding-Final"
	remaining := (64 << 10) - len(finalName) - 4
	for name, values := range headers {
		for _, value := range values {
			remaining -= len(name) + len(value) + 4
		}
	}
	if remaining < 0 || remaining > 8192 {
		t.Fatal("invalid aggregate fixture size")
	}
	headers.Set(finalName, strings.Repeat("y", remaining))
	if _, err := verifier.VerifyAt(headers, []byte(fixture.Body), clock); err != nil {
		t.Fatal(err)
	}
	headers.Set(finalName, strings.Repeat("y", remaining+1))
	if _, err := verifier.VerifyAt(headers, []byte(fixture.Body), clock); !errors.Is(err, webhook.ErrInvalidDelivery) {
		t.Error("accepted excess aggregate header size")
	}
}
