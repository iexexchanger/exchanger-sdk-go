package exchanger

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// TestOriginPolicy exercises config validation without any live requests.
// Numeric loopback origins alone qualify for explicit development HTTP.
func TestOriginPolicy(t *testing.T) {
	for _, origin := range []string{"https://example.test", "https://example.test/", "http://127.0.0.1:12345", "http://127.12.34.56", "http://[::1]:8000"} {
		if _, err := newSession(Config{BaseURL: origin, AllowInsecureLoopback: true}); err != nil {
			t.Errorf("rejected %q: %v", origin, err)
		}
	}
	for _, origin := range []string{"", "https://user:pass@example.test", "https://example.test/api/v3", "https://example.test?",
		"https://example.test#", "https://example.test:99999", "https://:443", "https://example.test:",
		"http://localhost:8080", "http://127.0.0.1.example.test", "http://example.test", "http://[::2]"} {
		if _, err := newSession(Config{BaseURL: origin, AllowInsecureLoopback: true}); err == nil {
			t.Errorf("accepted %q", origin)
		}
	}
	for _, config := range []Config{
		{BaseURL: "http://127.0.0.1"}, {APIKey: "partial"}, {APIKey: "invalid\r\n", Secret: "example"},
		{Secret: "partial"}, {Locale: "en--US"}, {Locale: strings.Repeat("a", 65)}, {Locale: "日本語"},
		{Timeout: -1}, {MaxResponseBytes: -1}, {MaxResponseBytes: math.MaxInt64}, {MaxRequestBytes: math.MaxInt64},
		{MaxUploadBytes: -1}, {MaxResponseTokens: -1}, {MaxResponseArrayItems: -1}, {MaxQueryBytes: -1}, {MaxQueryPairs: -1},
	} {
		if config.BaseURL == "" {
			config.BaseURL = "https://example.test"
		}
		if _, err := newSession(config); err == nil {
			t.Errorf("accepted invalid configuration %+v", config)
		}
	}
}

// TestPublicAndPrivateCalls uses concurrent requests on one session to check
// that anonymous traffic never inherits credentials or per-call headers.
func TestPublicAndPrivateCalls(t *testing.T) {
	ping := pingDocument(t)
	var seen sync.Map
	client := wireSession(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v3/ping" {
			for _, name := range []string{"Authorization", "X-Api-Signature", "X-Api-Nonce", "X-Api-Timestamp", "X-Api-Signature-Version", "X-Correlation-Id"} {
				if r.Header.Get(name) != "" {
					t.Errorf("public request included %s", name)
				}
			}
		} else {
			verifyWire(t, r, nil)
			if _, duplicate := seen.LoadOrStore(r.Header.Get("X-Api-Nonce"), true); duplicate {
				t.Error("reused nonce")
			}
		}
		_, _ = w.Write(ping)
	})
	var group sync.WaitGroup
	for index := range 16 {
		group.Go(func() {
			op := operation.SystemCheck
			arg := arguments{}
			if index%2 == 1 {
				op = operation.SystemAuthenticate
				arg.CorrelationID = "private"
			}
			reply, err := client.execute(t.Context(), op, arg)
			if err != nil || reply.Meta.Message != "OK" || reply.Meta.Timestamp.Format(time.RFC3339Nano) != "2026-11-21T18:40:40.613566Z" {
				t.Errorf("unexpected ping metadata or error: %v", err)
			}
		})
	}
	group.Wait()
	anonymous, err := newSession(Config{BaseURL: "https://example.test"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = anonymous.execute(t.Context(), operation.SystemAuthenticate, arguments{})
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("anonymous private request error = %v", err)
	}
}

// TestTransportBoundaries checks that redirects cannot trigger follow-up
// requests and a socket failure never silently replays a signed request.
func TestTransportBoundaries(t *testing.T) {
	var calls atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("followed redirect")
	}))
	t.Cleanup(destination.Close)
	client := wireSession(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1, 2:
			http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
		default:
			conn, _, err := http.NewResponseController(w).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = conn.Close()
		}
	})
	for _, op := range []operation.Definition{operation.SystemCheck, operation.SystemAuthenticate} {
		_, err := client.execute(t.Context(), op, arguments{})
		var protocol *ProtocolError
		if !errors.As(err, &protocol) || protocol.Meta.HTTPStatus != 307 {
			t.Errorf("redirect error = %v", err)
		}
	}
	_, err := client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
	var failure *TransportError
	if !errors.As(err, &failure) || calls.Load() != 3 {
		t.Fatalf("unexpected retry or error: calls=%d err=%v", calls.Load(), err)
	}
}

// TestContextLifecycle checks pre-cancelled requests never start and the
// configured timeout also interrupts an incomplete response body.
func TestContextLifecycle(t *testing.T) {
	var sent atomic.Int32
	client := wireSession(t, func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		w.Header().Set("X-Request-Id", "partial")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("connection remained open after timeout")
		}
	})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.execute(ctx, operation.SystemAuthenticate, arguments{}); !errors.Is(err, context.Canceled) || sent.Load() != 0 {
		t.Fatalf("cancellation failed: %v", err)
	}
	client.config.Timeout = 250 * time.Millisecond
	_, err := client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
	var failure *TransportError
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &failure) || failure.Meta.RequestID != "partial" || sent.Load() != 1 {
		t.Fatalf("timeout failed: %v", err)
	}
}

// TestTLSProtocol validates certificate checks and explicit HTTP/1.1
// negotiation even when the server and caller's transport support HTTP/2.
func TestTLSProtocol(t *testing.T) {
	ping := pingDocument(t)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 1 || r.TLS.NegotiatedProtocol != "http/1.1" {
			t.Error("unexpected negotiated protocol")
		}
		verifyWire(t, r, nil)
		_, _ = w.Write(ping)
	}))
	server.EnableHTTP2 = true
	server.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	server.StartTLS()
	t.Cleanup(server.Close)
	config := Config{BaseURL: server.URL, APIKey: "42|synthetic", Secret: signingFixture}
	client, err := newSession(config)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
	var unknown x509.UnknownAuthorityError
	if !errors.As(err, &unknown) {
		t.Fatalf("untrusted certificate accepted or error unavailable: %v", err)
	}
	config.Transport = server.Client().Transport
	client, err = newSession(config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.execute(t.Context(), operation.SystemAuthenticate, arguments{}); err != nil {
		t.Fatal(err)
	}
	if config.Transport.(*http.Transport).DisableKeepAlives {
		t.Error("altered caller transport")
	}
}

// TestResponseBudgets covers compressed headers, decoded expansion, broken
// streams and malformed documents. Trace headers survive every failure.
func TestResponseBudgets(t *testing.T) {
	ping := pingDocument(t)
	compress := func(raw []byte) []byte {
		t.Helper()
		var sink bytes.Buffer
		writer := gzip.NewWriter(&sink)
		if _, err := writer.Write(raw); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		return sink.Bytes()
	}
	valid := compress(ping)
	emptyMembers := append(bytes.Repeat(compress(nil), 100), valid...)
	damaged := bytes.Clone(valid)
	damaged[len(damaged)-8] ^= 1
	for _, test := range []struct {
		name     string
		wire     []byte
		encoding string
		maxBytes int
		valid    bool
	}{
		{"identity", ping, "identity", len(ping), true},
		{"wire cap", ping, "", len(ping) - 1, false},
		{"gzip", valid, "GZIP", len(ping), true},
		{"expanded", valid, "gzip", len(ping) - 1, false},
		{"empty gzip members", emptyMembers, "gzip", len(emptyMembers) - 1, false},
		{"exact gzip boundary", emptyMembers, "gzip", len(emptyMembers), true},
		{"bad checksum", damaged, "gzip", len(ping), false},
		{"bad header", ping, "gzip", len(ping), false},
		{"unknown encoding", ping, "br", len(ping), false},
		{"malformed", []byte("<html>service down"), "", 100, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := wireSession(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept-Encoding") != "gzip" {
					t.Error("gzip negotiation missing")
				}
				w.Header().Set("X-Request-Id", "proxy")
				w.Header().Set("Retry-After", "7")
				w.Header().Set("Content-Encoding", test.encoding)
				w.WriteHeader(200)
				w.(http.Flusher).Flush()
				_, _ = w.Write(test.wire)
			})
			client.config.MaxResponseBytes = int64(test.maxBytes)
			reply, err := client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
			if test.valid {
				if err != nil || !bytes.Equal(reply.Raw, ping) {
					t.Fatalf("valid response failed: %v", err)
				}
				return
			}
			var invalid *ProtocolError
			if !errors.As(err, &invalid) || invalid.Meta.RequestID != "proxy" || invalid.Meta.RetryAfter != "7" {
				t.Fatalf("unexpected rejection: %v", err)
			}
		})
	}
}

// TestResponseContract checks exact token and array budgets before typed
// decoding. Neither a broken envelope nor JSON null represents success.
func TestResponseContract(t *testing.T) {
	const raw = `{"state":0,"message":"OK","result":[0,0,0],"meta":{"request_id":"id","correlation_id":"trace","timestamp":"2026-11-21T18:40:40Z"}}`
	meta := Metadata{HTTPStatus: 200}
	client := &session{config: Config{MaxResponseTokens: 18, MaxResponseArrayItems: 3}}
	if _, err := client.decode([]byte(raw), meta); err != nil {
		t.Fatal(err)
	}
	client.config.MaxResponseTokens = 17
	if _, err := client.decode([]byte(raw), meta); err == nil {
		t.Fatal("ignored token limit")
	}
	client.config.MaxResponseTokens = 100
	client.config.MaxResponseArrayItems = 2
	if _, err := client.decode([]byte(raw), meta); err == nil {
		t.Fatal("ignored array limit")
	}
	client.config.MaxResponseArrayItems = 10
	for _, broken := range []string{
		strings.Replace(raw, "[0,0,0]", "null", 1),
		strings.Replace(raw, `"state":0`, `"state":0,"state":0`, 1),
		strings.Replace(raw, `"state":0`, `"state":2`, 1),
		strings.Replace(raw, `"request_id"`, `"missing"`, 1),
		strings.Replace(raw, `"message":"OK"`, `"message":null`, 1),
	} {
		if _, err := client.decode([]byte(broken), meta); err == nil {
			t.Error("accepted invalid success envelope")
		}
	}
	if _, err := client.decode([]byte(raw), Metadata{HTTPStatus: 500}); err == nil {
		t.Fatal("accepted failed HTTP status")
	}
}

// failedTrip supplies a nested URL error so the test can verify that only
// its original leaf cause survives transport failure normalization.
type failedTrip struct{ cause error }

// RoundTrip never contacts the network. A realistic wrapper includes query
// data that must stay out of the returned diagnostic and unwrapped cause.
func (f failedTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: &url.Error{Op: "Read", URL: r.URL.String(), Err: f.cause}}
}

// TestFailurePrivacy checks explicit error inspection independently from
// default formatting, structured logging, JSON serialization and unwrapping.
func TestFailurePrivacy(t *testing.T) {
	const private = "synthetic-private-never-log"
	const failure = `{"state":1,"code":422,"message":"synthetic-private-never-log","error":{"code":"future-code\nsynthetic-private-never-log","type":{"ignored":true},"details":{"key":"synthetic-private-never-log"}},"meta":{"request_id":"id","correlation_id":"trace","timestamp":"2026-11-21T18:40:40Z"}}`
	client := wireSession(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(422)
		_, _ = io.WriteString(w, failure)
	})
	_, err := client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
	var api *APIError
	if !errors.As(err, &api) || api.Message != private || api.Code != "future-code\n"+private ||
		api.Meta.HTTPStatus != 422 || api.Meta.RetryAfter != "2" || api.Meta.RequestID != "id" || string(api.Raw) != failure ||
		!bytes.Contains(api.Details, []byte(private)) {
		t.Fatalf("API failure details unavailable: %v", err)
	}
	sentinel := errors.New("fixture failure")
	config := Config{BaseURL: "https://example.test", APIKey: private, Secret: private, Transport: failedTrip{sentinel}}
	client, err = newSession(config)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.execute(t.Context(), operation.HistoryList, arguments{Query: url.Values{"filter[name]": {private}}})
	var urlError *url.Error
	if !errors.Is(err, sentinel) || errors.As(err, &urlError) {
		t.Fatal("URL retained or leaf cause lost")
	}
	for _, value := range []any{err, api, *api, api.Meta, decodingError(api.Meta, "invalid result"), config, &config, client, Upload{Filename: private, Data: []byte(private)}} {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var logs bytes.Buffer
		slog.New(slog.NewJSONHandler(&logs, nil)).Info("failure", "value", value)
		if bytes.Contains(raw, []byte(private)) || strings.Contains(logs.String(), private) {
			t.Errorf("%T leaked in JSON/logging", value)
		}
		for _, verb := range []string{"%v", "%+v", "%#v", "%q", "%d", "%x"} {
			if strings.Contains(fmt.Sprintf(verb, value), private) {
				t.Errorf("%T exposed sensitive data via %s", value, verb)
			}
		}
	}
}

// TestDefaultBudgets pins the cross-language delivery profile. The default
// response cap must still allow multi-megabyte, low-complexity catalogs.
func TestDefaultBudgets(t *testing.T) {
	client, err := newSession(Config{BaseURL: "https://example.test"})
	if err != nil {
		t.Fatal(err)
	}
	settings := client.config
	if settings.MaxRequestBytes != 1<<20 || settings.MaxResponseBytes != 8<<20 || settings.MaxUploadBytes != 16<<20 ||
		settings.Timeout != 30*time.Second || settings.MaxResponseTokens != 1_000_000 || settings.MaxResponseArrayItems != 10_000 {
		t.Fatal("unexpected default protocol limits")
	}
	raw := bytes.Replace(pingDocument(t), []byte("iEXExchanger"), bytes.Repeat([]byte("x"), 1<<20), 1)
	if _, err := client.decode(raw, Metadata{HTTPStatus: 200}); err != nil {
		t.Fatalf("valid large document rejected: %v", err)
	}
}

// TestResponseTimestamp exercises values the standard date parser would
// normalize, including an impossible offset and a comma before fractions.
// The timestamp must refer to the same instant in every SDK.
func TestResponseTimestamp(t *testing.T) {
	for _, timestamp := range []string{
		"2026-11-21T18:40:40+24:00",
		"2026-11-21T18:40:40-03:60",
		"2026-11-21T18:40:40,5Z",
		"2026-11-21T8:40:40Z",
	} {
		var meta Metadata
		document := fmt.Sprintf(`{"request_id":"id","correlation_id":"trace","timestamp":%q}`, timestamp)
		if err := meta.readMeta([]byte(document)); err == nil {
			t.Errorf("accepted ambiguous timestamp %q", timestamp)
		}
	}
}

// TestResponseMetadata verifies complete pagination and API extension data,
// including exact decimal spelling and a cursor containing URL punctuation.
func TestResponseMetadata(t *testing.T) {
	const prefix = `{"state":0,"message":"OK","result":[],"meta":{"request_id":"id","correlation_id":"corr","timestamp":"2026-11-21T18:40:40Z","sort":["-id"],"filters":[],"summary":{"amount":"1.2300"},"pagination":`
	client := &session{config: Config{MaxResponseTokens: 256, MaxResponseArrayItems: 100}}
	decode := func(page string) (response, error) {
		return client.decode([]byte(prefix+page+"}}"), Metadata{HTTPStatus: 200})
	}
	cursor, err := decode(`{"mode":"cursor","cursor":null,"per_page":25,"has_more":true,"next_cursor":"a+/=","sort":["-id"]}`)
	if err != nil {
		t.Fatal(err)
	}
	meta := cursor.Meta
	if meta.Pagination == nil || meta.Pagination.NextCursor == nil || *meta.Pagination.NextCursor != "a+/=" ||
		string(meta.Filters) != "[]" || string(meta.Summary) != `{"amount":"1.2300"}` || len(meta.Sort) != 1 || meta.Sort[0] != "-id" {
		t.Fatal("cursor metadata lost fields")
	}
	numbered, err := decode(`{"mode":"page","current_page":1,"per_page":25,"last_page":1,"total":0,"has_more":false,"from":null,"to":null}`)
	if err != nil || numbered.Meta.Pagination == nil || numbered.Meta.Pagination.Total == nil || *numbered.Meta.Pagination.Total != 0 {
		t.Fatalf("empty page metadata unavailable: %v", err)
	}
	for _, page := range []string{
		`null`,
		`{"mode":"unknown","per_page":1,"has_more":false}`,
		`{"mode":"page","current_page":0,"per_page":25,"last_page":1,"total":0,"has_more":false}`,
		`{"mode":"cursor","cursor":null,"per_page":25,"has_more":false,"next_cursor":null}`,
		`{"mode":"cursor","cursor":null,"per_page":25,"has_more":false,"next_cursor":null,"sort":["id"]}`,
		`{"mode":"cursor","cursor":null,"per_page":25,"has_more":true,"next_cursor":null,"sort":["-id"]}`,
		`{"mode":"cursor","cursor":null,"per_page":25,"has_more":null,"next_cursor":null}`,
	} {
		if _, err := decode(page); err == nil {
			t.Errorf("malformed pagination accepted: %s", page)
		}
	}
}

// TestPinnedAPIFailure checks a real versioned API example. Querying fields
// explicitly must retain localized server text and structured error details.
func TestPinnedAPIFailure(t *testing.T) {
	failure, err := os.ReadFile("testdata/contract/signature-required.json")
	if err != nil {
		t.Fatal(err)
	}
	client := wireSession(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write(failure)
	})
	_, err = client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
	var api *APIError
	if !errors.As(err, &api) || api.Code != "signature_required" ||
		api.Message != "HMAC signature is required for this API token." || api.Meta.RetryAfter != "2" ||
		api.Meta.RequestID != "1b2e3571-013b-4305-bdcf-1d53bb1cdaee" ||
		!bytes.Contains(api.Details, []byte("hmac-sha256-v2")) || !bytes.Equal(api.Raw, failure) {
		t.Fatalf("incomplete signed failure %v", err)
	}
}

// TestReplayHeaderContract ensures uncertain writes never look like new
// submissions because a proxy duplicated or rewrote the replay indicator.
// Failures preserve the HTTP status and the available header trace.
func TestReplayHeaderContract(t *testing.T) {
	ping := pingDocument(t)
	for _, tc := range []struct {
		name     string
		values   []string
		valid    bool
		replayed bool
	}{
		{"absent", nil, true, false},
		{"yes", []string{"TRUE"}, true, true},
		{"no", []string{"False"}, true, false},
		{"empty", []string{""}, false, false},
		{"numeric", []string{"1"}, false, false},
		{"unrecognized", []string{"maybe"}, false, false},
		{"combined", []string{"true, false"}, false, false},
		{"repeated", []string{"true", "true"}, false, false},
		{"conflicting", []string{"false", "true"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := wireSession(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-Request-Id", "trace")
				for _, value := range tc.values {
					w.Header().Add("Idempotency-Replayed", value)
				}
				_, _ = w.Write(ping)
			})
			reply, err := client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
			if tc.valid {
				if err != nil || reply.Meta.IdempotencyReplayed != tc.replayed {
					t.Fatalf("incorrect replay decision or error: %v", err)
				}
				return
			}
			var invalid *ProtocolError
			if !errors.As(err, &invalid) || invalid.Meta.RequestID != "trace" || invalid.Meta.HTTPStatus != 200 {
				t.Fatalf("invalid replay indicator accepted or lost trace: %v", err)
			}
		})
	}
}

// TestErrorStatusConsistency keeps malformed error envelopes separate from
// actionable API refusals. The body must identify the same HTTP failure
// that the client observed, with an integer status and an exact error code.
func TestErrorStatusConsistency(t *testing.T) {
	client := &session{config: Config{MaxResponseTokens: 128, MaxResponseArrayItems: 10}}
	const failure = `{"state":1,"message":"failure","error":{"code":"unexpected","type":"unexpected","details":{}},` +
		`"meta":{"request_id":"request","correlation_id":"trace","timestamp":"2026-10-01T00:00:00Z"}`
	for _, tc := range []struct {
		status int
		code   string
	}{
		{200, `,"code":200`},
		{201, `,"code":422`},
		{422, `,"code":409`},
		{422, `,"code":"422"`},
		{422, `,"code":null`},
		{422, ""},
	} {
		_, err := client.decode([]byte(failure+tc.code+"}"), Metadata{HTTPStatus: tc.status})
		var invalid *ProtocolError
		if !errors.As(err, &invalid) || invalid.Meta.RequestID != "request" || invalid.Meta.HTTPStatus != tc.status {
			t.Errorf("HTTP %d with %q: %v", tc.status, tc.code, err)
		}
	}
}

// TestErrorDetailShape distinguishes a documented null detail from a missing
// field. Preserving the original detail bytes lets applications decode new
// validation keys and large numeric identifiers without losing precision.
func TestErrorDetailShape(t *testing.T) {
	for _, detail := range []string{"", "null", `{"account":9223372036854775807}`, "false", "[]", "1", `"text"`} {
		member := ""
		if detail != "" {
			member = `,"details":` + detail
		}
		failure := `{"state":1,"message":"Отказ","code":422,"error":{"code":"new_code"` + member + `},"meta":{"request_id":"err","correlation_id":"test","timestamp":"2026-01-01T00:00:00Z"}}`
		client := wireSession(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			if _, err := io.WriteString(w, failure); err != nil {
				t.Error(err)
			}
		})
		_, err := client.execute(t.Context(), operation.SystemAuthenticate, arguments{})
		if detail == "null" || strings.HasPrefix(detail, "{") {
			var api *APIError
			if !errors.As(err, &api) || api.Code != "new_code" || api.Message != "Отказ" || string(api.Details) != detail {
				t.Errorf("lost API error detail: %v", err)
			}
			continue
		}
		var protocol *ProtocolError
		if !errors.As(err, &protocol) || protocol.Meta.RequestID != "err" {
			t.Errorf("invalid details accepted or trace lost: %s", detail)
		}
	}
}
