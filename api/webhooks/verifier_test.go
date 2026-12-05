package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// deliveryFixture contains the exact bytes and headers produced by JPcoin's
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

// TestVerifierBodyLimit rejects a valid signed notification before hashing when
// it exceeds the selected limit, while preserving acceptance at that limit.
func TestVerifierBodyLimit(t *testing.T) {
	fixture, headers := loadFixture(t)
	now := time.Unix(fixture.Now, 0)
	if _, err := NewVerifierWithBodyLimit(fixture.Secret, 0); err == nil {
		t.Fatal("expected zero body limit to be rejected")
	}
	if _, err := NewVerifierWithBodyLimit(fixture.Secret, -1); err == nil {
		t.Fatal("expected negative body limit to be rejected")
	}

	limited, err := NewVerifierWithBodyLimit(fixture.Secret, len(fixture.Body)-1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limited.VerifyAt(headers, []byte(fixture.Body), now); !errors.Is(err, ErrInvalidNotification) {
		t.Fatalf("expected size rejection, got %v", err)
	}

	exact, err := NewVerifierWithBodyLimit(fixture.Secret, len(fixture.Body))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exact.VerifyAt(headers, []byte(fixture.Body), now); err != nil {
		t.Fatalf("expected a valid delivery at the size limit: %v", err)
	}

	standard, err := NewVerifier(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if standard.maxBodyBytes != DefaultWebhookBodyLimit {
		t.Fatalf("unexpected default body limit: %d", standard.maxBodyBytes)
	}
}

// TestVerifierBoundsUnauthenticatedHeaders rejects oversized header maps,
// names, values, and aggregate bytes before signature verification.
func TestVerifierBoundsUnauthenticatedHeaders(t *testing.T) {
	fixture, original := loadFixture(t)
	verifier, err := NewVerifier(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(fixture.Now, 0)

	longName := "X-" + strings.Repeat("a", maxWebhookHeaderNameBytes-2)
	longValue := strings.Repeat("v", maxWebhookHeaderValueBytes)
	for _, testcase := range []struct {
		name   string
		mutate func(http.Header)
	}{
		{name: "oversized name", mutate: func(headers http.Header) {
			headers.Set(longName+"a", "v")
		}},
		{name: "oversized value", mutate: func(headers http.Header) {
			headers.Set("X-Padding", longValue+"v")
		}},
		{name: "too many fields", mutate: func(headers http.Header) {
			for index := 0; index <= maxWebhookHeaderFields-len(original); index++ {
				headers.Set("X-Padding-"+strconv.Itoa(index), "v")
			}
		}},
		{name: "too many values", mutate: func(headers http.Header) {
			headers["X-Padding"] = make([]string, maxWebhookHeaderValues-len(original)+1)
		}},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			headers := original.Clone()
			testcase.mutate(headers)
			if withinWebhookHeaderLimit(headers) {
				t.Fatal("oversized headers passed the work budget")
			}
			if _, err := verifier.VerifyAt(headers, []byte(fixture.Body), now); !errors.Is(err, ErrInvalidNotification) {
				t.Fatalf("oversized headers returned %v, want invalid notification", err)
			}
		})
	}

	for _, testcase := range []struct {
		name  string
		value string
	}{
		{name: "name", value: longName},
		{name: "value", value: longValue},
	} {
		t.Run("exact "+testcase.name+" boundary", func(t *testing.T) {
			headers := original.Clone()
			if testcase.name == "name" {
				headers.Set(testcase.value, "v")
			} else {
				headers.Set("X-Padding", testcase.value)
			}
			if !withinWebhookHeaderLimit(headers) {
				t.Fatal("exact header boundary was rejected")
			}
			if _, err := verifier.VerifyAt(headers, []byte(fixture.Body), now); err != nil {
				t.Fatalf("valid signed notification with unrelated header failed: %v", err)
			}
		})
	}

	headers := original.Clone()
	for index := 0; index < 7; index++ {
		headers.Set("X-Padding-"+strconv.Itoa(index), longValue)
	}
	usedBytes := 0
	for name, values := range headers {
		for _, value := range values {
			usedBytes += len(name) + len(value) + 4
		}
	}
	const finalName = "X-Padding-Final"
	remaining := maxWebhookHeaderBytes - usedBytes - len(finalName) - 4
	if remaining < 0 || remaining > maxWebhookHeaderValueBytes {
		t.Fatalf("aggregate boundary fixture has invalid remainder: %d", remaining)
	}
	headers.Set(finalName, strings.Repeat("v", remaining))
	if !withinWebhookHeaderLimit(headers) {
		t.Fatal("exact aggregate header boundary was rejected")
	}
	if _, err := verifier.VerifyAt(headers, []byte(fixture.Body), now); err != nil {
		t.Fatalf("valid signed notification at aggregate boundary failed: %v", err)
	}
	headers.Set(finalName, strings.Repeat("v", remaining+1))
	if withinWebhookHeaderLimit(headers) {
		t.Fatal("aggregate bytes beyond the limit were accepted")
	}
}

// TestVerifierBoundsEventType checks the signed event header's own byte limit
// before its printable-character pattern or HMAC input is constructed.
func TestVerifierBoundsEventType(t *testing.T) {
	_, original := loadFixture(t)
	headers := original.Clone()
	headers.Set("X-Webhook-Event-Type", strings.Repeat("x", maxWebhookEventTypeBytes))
	if _, ok := collectSignedHeaders(headers); !ok {
		t.Fatal("event type at the configured byte boundary was rejected")
	}
	headers.Set("X-Webhook-Event-Type", strings.Repeat("x", maxWebhookEventTypeBytes+1))
	if _, ok := collectSignedHeaders(headers); ok {
		t.Fatal("oversized event type reached signature processing")
	}
}

// TestVerifierRejectsFractionalSignedStatus proves that a correctly signed
// malformed notification cannot round a fractional status into an integer.
func TestVerifierRejectsFractionalSignedStatus(t *testing.T) {
	fixture, headers := loadFixture(t)
	body := strings.Replace(fixture.Body, `"from_status":2`, `"from_status":9007199254740990.5`, 1)
	if body == fixture.Body {
		t.Fatal("fixture does not contain the expected status field")
	}
	resignFixture(headers, body, fixture.Secret)

	verifier, err := NewVerifier(fixture.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.VerifyAt(headers, []byte(body), time.Unix(fixture.Now, 0)); !errors.Is(err, ErrInvalidNotification) {
		t.Fatalf("expected fractional status rejection, got %v", err)
	}
}

// TestStatusNumberPreservesIntegerSemantics checks exact decimal and exponent
// forms at the interoperable limit without accepting rounded fractions.
func TestStatusNumberPreservesIntegerSemantics(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  int64
		valid bool
	}{
		{"zero", "0", 0, true},
		{"negative zero", "-0", 0, true},
		{"negative integer", "-2", -2, true},
		{"integer decimal", "2.0", 2, true},
		{"integer exponent", "2e0", 2, true},
		{"decimal exponent", "1.2e1", 12, true},
		{"negative exponent integer", "100e-2", 1, true},
		{"large but safe exponent", "1e15", 1_000_000_000_000_000, true},
		{"zero with huge exponent", "0e999999999999999999999", 0, true},
		{"maximum safe integer", "9007199254740991", maxSafeInteger, true},
		{"maximum safe decimal", "9007199254740991.0", maxSafeInteger, true},
		{"fraction near safe limit", "9007199254740990.5", 0, false},
		{"small fractional part", "2.0000000000000001", 0, false},
		{"outside safe range", "9007199254740992", 0, false},
		{"huge exponent", "1e999999999999999999999", 0, false},
		{"negative fractional exponent", "2e-1", 0, false},
		{"string", `"2"`, 0, false},
		{"malformed number", "01", 0, false},
	}

	for _, testcase := range tests {
		t.Run(testcase.name, func(t *testing.T) {
			actual := statusNumber(json.RawMessage(testcase.value))
			if (actual != nil) != testcase.valid {
				t.Fatalf("statusNumber(%s) valid=%v, want %v", testcase.value, actual != nil, testcase.valid)
			}
			if actual != nil && *actual != testcase.want {
				t.Fatalf("statusNumber(%s)=%d, want %d", testcase.value, *actual, testcase.want)
			}
		})
	}
}

// resignFixture signs changed fixture bytes with the synthetic endpoint secret.
// The result exercises payload validation after successful authentication.
func resignFixture(headers http.Header, body, secret string) {
	digest := sha256.Sum256([]byte(body))
	canonical := strings.Join([]string{
		"webhook-v2",
		headers.Get("X-Webhook-Event-Id"),
		headers.Get("X-Webhook-Event-Type"),
		headers.Get("X-Webhook-Timestamp"),
		headers.Get("X-Webhook-Attempt"),
		headers.Get("X-Webhook-Nonce"),
		hex.EncodeToString(digest[:]),
	}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	headers.Set("X-Webhook-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
}
