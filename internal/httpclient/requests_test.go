package httpclient

import (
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
	"strings"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

const writeTestSecret = "synthetic-core-write-secret"

// TestCanonicalQuery matches the canonical query fixtures published by JPcoin.
func TestCanonicalQuery(t *testing.T) {
	cases := []struct {
		name  string
		query api.Query
		want  string
	}{
		{
			name: "array indices preserve input order",
			query: api.Query{"per_page": 10, "filter": map[string]any{
				"status_id": []int{7, 4}, "currency": "USDT",
			}},
			want: "filter%5Bcurrency%5D=USDT&filter%5Bstatus_id%5D%5B0%5D=7&filter%5Bstatus_id%5D%5B1%5D=4&per_page=10",
		},
		{
			name: "RFC3986 reserves different characters from form encoding",
			query: api.Query{"filter": map[string]string{
				"email": "o'connor+test@example.test", "tracking_id": "Оплата !()*~",
			}},
			want: "filter%5Bemail%5D=o%27connor%2Btest%40example.test&filter%5Btracking_id%5D=%D0%9E%D0%BF%D0%BB%D0%B0%D1%82%D0%B0%20%21%28%29%2A~",
		},
		{
			name: "booleans and empty values match PHP query parsing",
			query: api.Query{"filter": map[string]any{
				"flag_true": true, "flag_false": false, "optional": nil, "empty": "",
			}},
			want: "filter%5Bempty%5D=&filter%5Bflag_false%5D=0&filter%5Bflag_true%5D=1",
		},
		{
			name: "spaces are part of the signed value",
			query: api.Query{"filter": map[string]api.Decimal{
				"currency": " USDT ",
			}},
			want: "filter%5Bcurrency%5D=%20USDT%20",
		},
		{
			name: "Unicode formatting characters are part of the signed value",
			query: api.Query{"filter": map[string]string{
				"currency": "\u200b\u00a0USDT\u2060",
			}},
			want: "filter%5Bcurrency%5D=%E2%80%8B%C2%A0USDT%E2%81%A0",
		},
	}
	for _, testcase := range cases {
		t.Run(testcase.name, func(t *testing.T) {
			got, err := canonicalQuery(testcase.query)
			if err != nil || got != testcase.want {
				t.Fatalf("canonical query = %q, error = %v, want %q", got, err, testcase.want)
			}
		})
	}
}

// TestDoSignsExactJSON verifies the actual bytes sent for a replayable write.
func TestDoSignsExactJSON(t *testing.T) {
	const query = "filter%5Bname%5D=A%20%2B%20B&sort=-id"
	const key = "orders-replay-001"
	const raw = `{ "amount": "1234567890.123456789012345678", "snapshot": { "name": "<USDT>" } }`
	seen := make(chan string, 2)
	executor := requestExecutor(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RawQuery != query || r.URL.Path != "/api/v3/private/exchange/orders" {
			t.Errorf("unexpected request target: %s %s", r.Method, r.URL)
		}
		if r.Header.Get(idempotencyHeader) != key || r.Header.Get("X-Locale") != "ru" ||
			r.Header.Get("X-Correlation-Id") != "write-scenario-1" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("missing finalized write headers")
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != raw {
			t.Errorf("request body = %q, error = %v, want exact raw JSON", body, err)
		}
		checkWireSignature(t, r, body)
		seen <- r.Header.Get("X-Api-Nonce")

		w.Header().Set("Idempotency-Replayed", "true")
		w.Header().Set("X-RateLimit-Limit", "120")
		w.Header().Set("X-RateLimit-Remaining", "119")
		w.Header().Set("X-RateLimit-Reset", "30")
		w.Header().Set("X-Api-Quota-Period", "day")
		w.Header().Set("X-Api-Quota-Limit", "unlimited")
		w.Header().Set("X-Api-Quota-Used", "1")
		w.Header().Set("X-Api-Quota-Month-Limit", "3000")
		writeResponse(t, w, http.StatusCreated)
	})

	operation := Request{
		Method: http.MethodPost,
		Path:   "/private/exchange/orders",
		Signed: true,
		Query:  api.Query{"filter": map[string]string{"name": "A + B"}, "sort": "-id"},
		Body:   json.RawMessage(raw),
		Options: api.RequestOptions{
			Locale: "ru", CorrelationID: "write-scenario-1", IdempotencyKey: " " + key + " ",
		},
	}
	if diagnostic, err := json.Marshal(operation.Query); err != nil || string(diagnostic) != `"api.Query{[redacted]}"` {
		t.Fatalf("query diagnostic JSON = %s, error = %v, want redaction before exact wire signing", diagnostic, err)
	}
	if diagnostic, err := json.Marshal(operation.Options); err != nil || string(diagnostic) != `"api.RequestOptions{[redacted]}"` {
		t.Fatalf("request options diagnostic JSON = %s, error = %v, want redaction before exact wire signing", diagnostic, err)
	}
	for range 2 {
		response, err := Do[map[string]api.Decimal](t.Context(), executor, operation)
		if err != nil {
			t.Fatal(err)
		}
		metadata := response.Metadata
		if response.Result["amount"] != "1234567890.123456789012345678" ||
			metadata.HTTPStatus != http.StatusCreated || !metadata.IdempotencyReplayed ||
			metadata.Pagination == nil || metadata.Pagination.NextCursor == nil || *metadata.Pagination.NextCursor != "opaque-cursor" ||
			string(metadata.Filters) != "[]" || len(metadata.Sort) != 1 || metadata.Sort[0] != "-id" ||
			metadata.RateLimit == nil || metadata.RateLimit.Remaining == nil || *metadata.RateLimit.Remaining != 119 ||
			metadata.Quota == nil || metadata.Quota.Limit != "unlimited" || metadata.Quota.MonthLimit != "3000" {
			t.Fatalf("response lost its exact amount or request metadata: %#v", response)
		}
	}

	if first, second := <-seen, <-seen; first == "" || first == second {
		t.Error("replaying a write must generate a new nonce")
	}
}

// TestDoSignsMultipartFile checks the one-file wire shape and the digest of the
// file rather than the multipart boundary.
func TestDoSignsMultipartFile(t *testing.T) {
	file := api.Upload{Filename: "screen shot.png", ContentType: "image/png", Content: []byte{0, 1, 0xff}}
	if diagnostic, err := json.Marshal(file); err != nil || string(diagnostic) != `"api.Upload{[redacted]}"` {
		t.Fatalf("upload diagnostic JSON = %s, error = %v, want redaction before exact multipart signing", diagnostic, err)
	}
	const orderPath = "/private/exchange/orders/smoke%20order%2B7/receipts"
	executor := requestExecutor(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/api/v3"+orderPath {
			t.Errorf("escaped upload path = %q", r.URL.EscapedPath())
		}
		if r.ContentLength <= int64(len(file.Content)) || len(r.TransferEncoding) != 0 {
			t.Errorf("multipart upload lacks a fixed content length: %d, transfer encoding %v", r.ContentLength, r.TransferEncoding)
		}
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
		contents, err := io.ReadAll(part)
		if err != nil || string(contents) != string(file.Content) || part.FormName() != "file" ||
			part.FileName() != file.Filename || part.Header.Get("Content-Type") != file.ContentType {
			t.Error("multipart operation changed the file bytes or its metadata")
		}
		if _, err := reader.NextPart(); !errors.Is(err, io.EOF) {
			t.Error("multipart operation sent a second part")
		}

		checkWireSignature(t, r, contents)
		writeResponse(t, w, http.StatusCreated)
	})

	_, err := Do[json.RawMessage](t.Context(), executor, Request{
		Method: http.MethodPost, Path: orderPath, Signed: true, File: &file,
		Options: api.RequestOptions{IdempotencyKey: "receipt-key-01"},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestDoRejectsUnrecoverableWrites checks that the three durable writes require
// validated keys before any credential or data can leave the client.
func TestDoRejectsUnrecoverableWrites(t *testing.T) {
	executor := requestExecutor(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid local operation reached the wire")
	})
	for _, endpoint := range []string{
		"/private/exchange/orders", "/private/exchange/orders/42/receipts", "/private/partner/payouts",
	} {
		operation := Request{Method: http.MethodPost, Path: endpoint, Signed: true}
		_, err := Do[json.RawMessage](t.Context(), executor, operation)
		if !errors.Is(err, api.ErrIdempotencyKeyRequired) {
			t.Errorf("missing idempotency key for %s: %v", endpoint, err)
		}
		operation.Options.IdempotencyKey = "short"
		_, err = Do[json.RawMessage](t.Context(), executor, operation)
		if !errors.Is(err, api.ErrInvalidIdempotencyKey) {
			t.Errorf("invalid idempotency key for %s: %v", endpoint, err)
		}
	}
}

// TestResponseLimitAllowsLargeCatalogs verifies the default accepts a valid
// catalog beyond the former 1 MiB cap while an explicit smaller cap still
// rejects the response before JSON decoding.
func TestResponseLimitAllowsLargeCatalogs(t *testing.T) {
	const path = "/public/catalog"
	const valueSize = 1 << 20
	executor := requestExecutor(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-Id", "catalog-request")
		_, err := io.WriteString(w, `{"state":0,"message":"OK","result":{"catalog":"`+
			strings.Repeat("x", valueSize)+`"},"meta":{"request_id":"catalog-request","correlation_id":"catalog-request","timestamp":"2026-11-21T18:40:40Z"}}`)
		if err != nil {
			t.Error(err)
		}
	})

	request := Request{Method: http.MethodGet, Path: path}
	response, err := Do[map[string]string](t.Context(), executor, request)
	if err != nil || len(response.Result["catalog"]) != valueSize {
		t.Fatalf("default response limit rejected a valid catalog: size=%d, error=%v", len(response.Result["catalog"]), err)
	}

	limited := New(Config{Origin: executor.config.Origin, Timeout: time.Second, MaxResponseBytes: 1 << 20})
	_, err = Do[map[string]string](t.Context(), limited, request)
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "API response exceeds the size limit" ||
		protocolError.Metadata.RequestID != "catalog-request" {
		t.Fatalf("small response limit error = %#v, want bounded protocol error with metadata", err)
	}
}

// TestSuccessfulNullResultIsInvalid rejects a successful envelope with no
// usable payload, even when the caller requests a generic result type.
func TestSuccessfulNullResultIsInvalid(t *testing.T) {
	executor := requestExecutor(t, func(w http.ResponseWriter, _ *http.Request) {
		_, err := io.WriteString(w, `{"state":0,"message":"OK","result":null,"meta":{"request_id":"null-request","correlation_id":"null-request","timestamp":"2026-11-21T18:40:40Z"}}`)
		if err != nil {
			t.Error(err)
		}
	})

	_, err := Do[map[string]string](t.Context(), executor, Request{Method: http.MethodGet, Path: "/public/catalog"})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "invalid API result" || protocolError.Metadata.RequestID != "null-request" {
		t.Fatalf("successful null result error = %#v, want protocol error with metadata", err)
	}
}

// requestExecutor creates an independently addressed local test server.
func requestExecutor(t *testing.T, handler http.HandlerFunc) *Executor {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return New(Config{Origin: *origin, Token: "wire-fixture-token", Secret: writeTestSecret, Timeout: 2 * time.Second})
}

// checkWireSignature computes the expected HMAC independently from the
// captured request and its file or JSON bytes.
func checkWireSignature(t *testing.T, r *http.Request, signedBytes []byte) {
	t.Helper()
	digest := sha256.Sum256(signedBytes)
	canonical := strings.Join([]string{
		"v2", r.Method, r.URL.EscapedPath(), r.URL.RawQuery, hex.EncodeToString(digest[:]),
		r.Header.Get("X-Api-Timestamp"), r.Header.Get("X-Api-Nonce"), r.Header.Get("Idempotency-Key"),
	}, "\n")
	mac := hmac.New(sha256.New, []byte(writeTestSecret))
	fmt.Fprint(mac, canonical)
	if r.Header.Get("X-Api-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) ||
		r.Header.Get("Authorization") != "Bearer wire-fixture-token" || r.Header.Get("X-Api-Signature-Version") != "v2" {
		t.Error("request signature did not match the captured wire values")
	}
}

// writeResponse returns a synthetic success envelope with cursor metadata.
func writeResponse(t *testing.T, w http.ResponseWriter, status int) {
	t.Helper()
	w.WriteHeader(status)
	const fixture = `{"state":0,"message":"OK","result":{"amount":"1234567890.123456789012345678"},"meta":{"request_id":"request","correlation_id":"correlation","timestamp":"2026-11-21T18:40:40Z","pagination":{"mode":"cursor","per_page":1,"has_more":true,"next_cursor":"opaque-cursor"},"filters":[],"sort":["-id"]}}`
	if _, err := io.WriteString(w, fixture); err != nil {
		t.Error(err)
	}
}
