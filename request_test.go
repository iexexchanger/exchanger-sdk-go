package exchanger

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

const signingFixture = "synthetic-signature-secret"

// wireSession configures a private loopback origin under test control. Each
// handler receives the actual request constructed by the standard transport.
func wireSession(t *testing.T, handler http.HandlerFunc) *session {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := newSession(Config{BaseURL: server.URL, AllowInsecureLoopback: true,
		APIKey: "42|synthetic", Secret: signingFixture, Locale: "en-US"})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// pingDocument loads a public response from the pinned server contract so
// signature tests also exercise real envelope and timestamp parsing.
func pingDocument(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/contract/ping.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// verifyWire reconstructs the canonical string from bytes received on the
// socket. The digest deliberately uses no internal signing helpers.
func verifyWire(t *testing.T, r *http.Request, content []byte) {
	t.Helper()
	mac := hmac.New(sha256.New, []byte(signingFixture))
	fmt.Fprintf(mac, "v2\n%s\n%s\n%s\n%x\n%s\n%s\n%s", r.Method, r.URL.EscapedPath(),
		r.URL.RawQuery, sha256.Sum256(content), r.Header.Get("X-Api-Timestamp"),
		r.Header.Get("X-Api-Nonce"), r.Header.Get("Idempotency-Key"))
	if r.Header.Get("X-Api-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) ||
		r.Header.Get("X-Api-Signature-Version") != "v2" || r.Header.Get("Authorization") != "Bearer 42|synthetic" {
		t.Error("wire signature or authentication mismatch")
	}
}

// TestSignedReplay preserves the caller's bytes and operation identity while
// requiring a fresh signature nonce on every explicit attempt.
func TestSignedReplay(t *testing.T) {
	const body = " { \"amount\": \"987.000000000123\", \"text\": \"<€>\" }\n"
	const key = "A-1:2._b"
	ping := pingDocument(t)
	nonces := make(chan string, 2)
	client := wireSession(t, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil || string(raw) != body || r.Header.Get("Content-Type") != "application/json" ||
			r.Header.Get("Idempotency-Key") != key || r.Header.Get("X-Locale") != "ru" ||
			r.Header.Get("X-Correlation-Id") != "test-1" {
			t.Error("request bytes or options changed")
		}
		verifyWire(t, r, raw)
		nonces <- r.Header.Get("X-Api-Nonce")
		w.Header().Set("Idempotency-Replayed", "true")
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-Api-Quota-Limit", "unlimited")
		_, _ = w.Write(ping)
	})
	for range 2 {
		reply, err := client.execute(t.Context(), operation.ExchangeSubmit, arguments{
			Key: key, Locale: "ru", CorrelationID: "test-1", JSON: json.RawMessage(body)})
		if err != nil {
			t.Fatal(err)
		}
		meta := reply.Meta
		if !bytes.Equal(reply.Raw, ping) || !meta.IdempotencyReplayed || meta.RateLimit == nil ||
			meta.RateLimit.Remaining == nil || *meta.RateLimit.Remaining != 0 || meta.Quota == nil || meta.Quota.Limit != "unlimited" {
			t.Fatal("response or metadata changed")
		}
	}
	if a, b := <-nonces, <-nonces; a == "" || b == "" || a == b {
		t.Fatal("expected two distinct nonces")
	}
}

// TestCanonicalTarget combines percent escapes, spaces, repeated indexed
// filters and a signed opaque path identifier in a real request.
func TestCanonicalTarget(t *testing.T) {
	ping := pingDocument(t)
	client := wireSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "filter%5Bname%5D=A%20%2B%21%2A~%E2%82%AC&filter%5Bstatus%5D%5B0%5D=7&filter%5Bstatus%5D%5B1%5D=4&sort=-id" ||
			r.URL.EscapedPath() != "/api/v3/private/exchange/orders/test%20order%2B7%2F%25/receipts" ||
			r.Header.Get("X-Locale") != "en-US" {
			t.Errorf("unexpected encoded target %s", r.RequestURI)
		}
		verifyWire(t, r, nil)
		_, _ = w.Write(ping)
	})
	_, err := client.execute(t.Context(), operation.PaymentsReceipts, arguments{
		Path:  map[string]string{"order": "test order+7/%"},
		Query: url.Values{"sort": {"-id"}, "filter[status]": {"7", "4"}, "filter[name]": {"A +!*~€"}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestSignedFile checks the digest over exactly one unchanged binary part,
// independent of multipart boundaries and MIME metadata.
func TestSignedFile(t *testing.T) {
	ping := pingDocument(t)
	upload := Upload{Filename: "screen shot.png", ContentType: "image/png", Data: []byte{0, 1, 0xff}}
	client := wireSession(t, func(w http.ResponseWriter, r *http.Request) {
		reader, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		part, err := reader.NextPart()
		if err != nil {
			t.Error(err)
			return
		}
		data, err := io.ReadAll(part)
		if err != nil || !bytes.Equal(data, upload.Data) || part.FormName() != "file" || part.FileName() != upload.Filename ||
			part.Header.Get("Content-Type") != upload.ContentType || r.ContentLength <= int64(len(data)) || len(r.TransferEncoding) != 0 {
			t.Error("unexpected multipart body")
		}
		if _, err := reader.NextPart(); err != io.EOF {
			t.Error("expected just one part")
		}
		verifyWire(t, r, data)
		_, _ = w.Write(ping)
	})
	client.config.MaxUploadBytes = 3
	_, err := client.execute(t.Context(), operation.PaymentsAttachReceipt, arguments{
		Path: map[string]string{"order": "one"}, Key: "receipt-42", Upload: &upload})
	if err != nil {
		t.Fatal(err)
	}
}

// TestLocalRejection prevents malformed parameters and oversized requests
// from reaching the configured origin or being implicitly normalized.
func TestLocalRejection(t *testing.T) {
	var count atomic.Int32
	client := wireSession(t, func(http.ResponseWriter, *http.Request) { count.Add(1) })
	client.config.MaxUploadBytes = 3
	client.config.MaxRequestBytes = 32
	client.config.MaxQueryPairs = 2
	client.config.MaxQueryBytes = 10
	reject := func(op operation.Definition, args arguments) {
		t.Helper()
		_, err := client.execute(t.Context(), op, args)
		var invalid *ValidationError
		if !errors.As(err, &invalid) {
			t.Errorf("expected local validation error, got %v", err)
		}
	}
	for _, key := range []string{"", "short", " invalid", "invalid/", "invalid\n", strings.Repeat("a", 192)} {
		reject(operation.ExchangeSubmit, arguments{Key: key, JSON: json.RawMessage("{}")})
	}
	for _, jsonBody := range []string{"", "[]", `{"x":1,"\u0078":2}`, strings.Repeat(" ", 32) + "{}"} {
		reject(operation.ExchangeSubmit, arguments{Key: "orders-123", JSON: json.RawMessage(jsonBody)})
	}
	for _, order := range []string{"", "  ", ".", "..", "a\n", strings.Repeat("%", 1<<20)} {
		reject(operation.PaymentsReceipts, arguments{Path: map[string]string{"order": order}})
	}
	for _, file := range []Upload{
		{Filename: "../a", Data: []byte("a")},
		{Filename: "a\nb", Data: []byte("a")},
		{Filename: "a", ContentType: "text/plain\r\nX: y", Data: []byte("a")},
		{Filename: "a", Data: []byte("1234")},
	} {
		reject(operation.PaymentsAttachReceipt, arguments{Key: "receipt-42", Path: map[string]string{"order": "1"}, Upload: &file})
	}
	reject(operation.HistoryList, arguments{Query: url.Values{"q": {"a", "b", "c"}}})
	reject(operation.HistoryList, arguments{Query: url.Values{"q": {"   "}}})
	reject(operation.SystemCheck, arguments{Locale: "en--US"})
	reject(operation.SystemCheck, arguments{CorrelationID: "test\n"})
	if count.Load() != 0 {
		t.Fatal("invalid operation reached network")
	}
}

// TestSignatureVector pins the exact v2 canonical lines to a precomputed
// server example. The trailing empty operation-key line is part of the MAC.
func TestSignatureVector(t *testing.T) {
	request, err := http.NewRequest(http.MethodGet, "https://example.test/api/v3/private/ping", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := signature(request, nil, "1796493600", "ping-fixture-v2", "sdk-unit-test-secret")
	const expected = "sha256=cdeaea6c4ebb9997a8342b18e0c2ac1bfa7106b672a482b788d4b2cee14ab856"
	if got != expected {
		t.Fatal("signature differs from the server vector")
	}
}

// TestEncodingLimits checks exact boundaries before and after percent
// escaping, plus the independent pair count and raw JSON byte caps.
func TestEncodingLimits(t *testing.T) {
	const expected = "a=%20%2B&b=%E2%82%AC"
	query := url.Values{"b": {"€"}, "a": {" +"}}
	got, err := canonicalQuery(query, 2, len(expected))
	if err != nil || got != expected {
		t.Fatalf("unexpected encoded query %q: %v", got, err)
	}
	if _, err := canonicalQuery(query, 2, len(expected)-1); err == nil {
		t.Fatal("ignored percent-encoded byte limit")
	}
	if _, err := canonicalQuery(query, 1, len(expected)); err == nil {
		t.Fatal("ignored pair count limit")
	}
	const body = " { \"x\": 0 } "
	if err := validateJSON(json.RawMessage(body), int64(len(body))); err != nil {
		t.Fatal(err)
	}
	if err := validateJSON(json.RawMessage(body), int64(len(body))-1); err == nil {
		t.Fatal("ignored whitespace in saved JSON")
	}
	path, err := bindPath("/private/exchange/orders/{order}", map[string]string{"order": strings.Repeat("%", 2048)})
	if err != nil || !strings.HasSuffix(path, strings.Repeat("%25", 2048)) {
		t.Fatal("exact path segment limit was rejected")
	}
	for _, id := range []string{"0", "-1", "+2", "01", "1.0"} {
		if _, err := bindPath("/private/exchange/routes/{route}", map[string]string{"route": id}); err == nil {
			t.Error("invalid numeric path accepted")
		}
	}
}
