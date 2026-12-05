package httpclient

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

const compressedResponseFixture = `{"state":0,"message":"OK","result":{"status":"ok"},"meta":{"request_id":"compressed-request","correlation_id":"compressed-correlation","timestamp":"2026-11-21T18:40:40Z"}}`

// TestGzipWireLimitRejectsEmptyMembers proves that gzip members with no decoded
// output still consume the configured response budget for both default clients.
func TestGzipWireLimitRejectsEmptyMembers(t *testing.T) {
	emptyMember := gzipResponseBytes(t, nil)
	compressedBody := bytes.Repeat(emptyMember, 5_000)
	const responseLimit int64 = 256
	if int64(len(compressedBody)) <= responseLimit {
		t.Fatal("compressed fixture does not exceed the wire budget")
	}

	for _, signed := range []bool{false, true} {
		name := "public"
		path := "/public/ping"
		if signed {
			name = "signed"
			path = "/private/ping"
		}
		t.Run(name, func(t *testing.T) {
			executor := requestExecutor(t, func(writer http.ResponseWriter, request *http.Request) {
				if request.Header.Get("Accept-Encoding") != "gzip" {
					t.Errorf("Accept-Encoding = %q, want explicit gzip negotiation", request.Header.Get("Accept-Encoding"))
				}
				if signed {
					checkWireSignature(t, request, nil)
				}
				writer.Header().Set("Content-Encoding", "gzip")
				writer.Header().Set("X-Request-Id", "compressed-header")
				// Closing the bounded client can interrupt this adversarial stream.
				_, _ = writer.Write(compressedBody)
			})
			config := *executor.config
			config.MaxResponseBytes = responseLimit
			limited := New(config)
			for _, transport := range []*http.Transport{
				limited.publicClient.Transport.(*http.Transport),
				limited.privateClient.Transport.(*http.Transport),
			} {
				if !transport.DisableCompression {
					t.Fatal("default transport must leave gzip bytes for bounded decoding")
				}
			}

			_, err := Do[map[string]string](t.Context(), limited, Request{
				Method: http.MethodGet, Path: path, Signed: signed,
			})
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != responseSizeLimitReason ||
				protocolError.Metadata.RequestID != "compressed-header" {
				t.Fatalf("empty gzip stream error = %#v, want wire size limit with header metadata", err)
			}
		})
	}
}

// TestGzipWireLimitRejectsLongHeader bounds a gzip filename field before the
// decoder can scan an arbitrarily long header with no JSON output.
func TestGzipWireLimitRejectsLongHeader(t *testing.T) {
	member := gzipResponseBytes(t, nil)
	member[3] |= 0x08 // FNAME is a null-terminated field after the fixed header.
	compressedBody := make([]byte, 0, len(member)+(1<<17)+1)
	compressedBody = append(compressedBody, member[:10]...)
	compressedBody = append(compressedBody, bytes.Repeat([]byte("n"), 1<<17)...)
	compressedBody = append(compressedBody, 0)
	compressedBody = append(compressedBody, member[10:]...)

	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Encoding", "gzip")
		_, _ = writer.Write(compressedBody)
	})
	config := *executor.config
	config.MaxResponseBytes = 256
	_, err := Do[map[string]string](t.Context(), New(config), Request{
		Method: http.MethodGet, Path: "/public/ping",
	})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != responseSizeLimitReason {
		t.Fatalf("long gzip header error = %#v, want wire size limit", err)
	}
}

// TestGzipDecodedLimitRejectsExpansion verifies that a small compressed body
// cannot expand beyond the same configured limit before JSON decoding.
func TestGzipDecodedLimitRejectsExpansion(t *testing.T) {
	const responseLimit int64 = 512
	decodedBody := strings.Replace(compressedResponseFixture, `"ok"`, `"`+strings.Repeat("x", 4_096)+`"`, 1)
	compressedBody := gzipResponseBytes(t, []byte(decodedBody))
	if int64(len(compressedBody)) >= responseLimit || int64(len(decodedBody)) <= responseLimit {
		t.Fatal("fixture must fit the wire budget and exceed the decoded budget")
	}

	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Encoding", "gzip")
		writer.Header().Set("X-Request-Id", "decoded-header")
		if _, err := writer.Write(compressedBody); err != nil {
			t.Error(err)
		}
	})
	config := *executor.config
	config.MaxResponseBytes = responseLimit
	_, err := Do[map[string]string](t.Context(), New(config), Request{
		Method: http.MethodGet, Path: "/public/ping",
	})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != responseSizeLimitReason ||
		protocolError.Metadata.RequestID != "decoded-header" {
		t.Fatalf("expanded gzip error = %#v, want decoded size limit with header metadata", err)
	}
}

// TestGzipWireLimitAcceptsExactBoundary checks that a complete compressed
// stream at the configured wire limit is read and one byte beyond is rejected.
func TestGzipWireLimitAcceptsExactBoundary(t *testing.T) {
	compressedBody := gzipResponseBytes(t, []byte("x"))
	response := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Encoding": []string{"gzip"}},
		Body:       io.NopCloser(bytes.NewReader(compressedBody)),
	}
	_, err := decode[string](response, int64(len(compressedBody)), defaultMaxResponseTokens, defaultMaxResponseArrayItems, 0, "")
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "invalid API response envelope" {
		t.Fatalf("exact wire boundary error = %#v, want an invalid JSON envelope", err)
	}

	response.Body = io.NopCloser(bytes.NewReader(compressedBody))
	_, err = decode[string](response, int64(len(compressedBody)-1), defaultMaxResponseTokens, defaultMaxResponseArrayItems, 0, "")
	protocolError, ok = errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != responseSizeLimitReason {
		t.Fatalf("over wire boundary error = %#v, want size limit", err)
	}
}

// TestGzipAndIdentityResponses verifies normal public and signed JSON bodies
// with and without compression, including a caller-injected HTTP transport.
func TestGzipAndIdentityResponses(t *testing.T) {
	cases := []struct {
		name            string
		contentEncoding string
		signed          bool
		customTransport bool
	}{
		{name: "public gzip", contentEncoding: "gzip"},
		{name: "signed gzip", contentEncoding: "GZIP", signed: true},
		{name: "public identity"},
		{name: "signed identity", signed: true},
		{name: "custom HTTP transport gzip", contentEncoding: "gzip", customTransport: true},
	}
	for _, testcase := range cases {
		t.Run(testcase.name, func(t *testing.T) {
			body := []byte(compressedResponseFixture)
			if strings.EqualFold(testcase.contentEncoding, "gzip") {
				body = gzipResponseBytes(t, body)
			}
			executor := requestExecutor(t, func(writer http.ResponseWriter, request *http.Request) {
				if request.Header.Get("Accept-Encoding") != "gzip" {
					t.Errorf("Accept-Encoding = %q, want gzip", request.Header.Get("Accept-Encoding"))
				}
				if testcase.signed {
					checkWireSignature(t, request, nil)
				}
				if testcase.contentEncoding != "" {
					writer.Header().Set("Content-Encoding", testcase.contentEncoding)
				}
				if _, err := writer.Write(body); err != nil {
					t.Error(err)
				}
			})
			config := *executor.config
			config.MaxResponseBytes = 1 << 10
			if testcase.customTransport {
				config.Transport = http.DefaultTransport.(*http.Transport).Clone()
			}
			client := New(config)
			path := "/public/ping"
			if testcase.signed {
				path = "/private/ping"
			}
			result, err := Do[map[string]string](t.Context(), client, Request{
				Method: http.MethodGet, Path: path, Signed: testcase.signed,
			})
			if err != nil || result.Result["status"] != "ok" ||
				result.Metadata.RequestID != "compressed-request" {
				t.Fatalf("response = %#v, error = %v, want typed result and metadata", result, err)
			}
		})
	}
}

// TestUnsupportedResponseEncoding rejects an encoding that the SDK cannot
// decode without consuming an attacker-controlled response body.
func TestUnsupportedResponseEncoding(t *testing.T) {
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Encoding", "br")
		writer.Header().Set("X-Request-Id", "unsupported-header")
		_, _ = io.WriteString(writer, compressedResponseFixture)
	})
	_, err := Do[map[string]string](t.Context(), executor, Request{
		Method: http.MethodGet, Path: "/public/ping",
	})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "unsupported API response encoding" ||
		protocolError.Metadata.RequestID != "unsupported-header" {
		t.Fatalf("unsupported encoding error = %#v, want protocol error with header metadata", err)
	}
}

// TestMalformedGzipResponse classifies invalid gzip headers and checksums as
// response protocol errors while retaining the available HTTP trace header.
func TestMalformedGzipResponse(t *testing.T) {
	badChecksum := gzipResponseBytes(t, []byte(compressedResponseFixture))
	badChecksum[len(badChecksum)-8] ^= 0x01
	for _, testcase := range []struct {
		name string
		body []byte
	}{
		{name: "invalid header", body: []byte("not a gzip member")},
		{name: "invalid checksum", body: badChecksum},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			response := &http.Response{
				StatusCode: http.StatusOK,
				Header: http.Header{
					"Content-Encoding": []string{"gzip"},
					"X-Request-Id":     []string{"malformed-header"},
				},
				Body: io.NopCloser(bytes.NewReader(testcase.body)),
			}
			_, err := decode[string](response, 1<<10, defaultMaxResponseTokens, defaultMaxResponseArrayItems, 0, "")
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid API response compression" ||
				protocolError.Metadata.RequestID != "malformed-header" {
				t.Fatalf("malformed gzip error = %#v, want protocol error with header metadata", err)
			}
		})
	}
}

// TestGzipResponseReadFailure preserves an underlying network read failure
// for errors.Is instead of classifying it as a malformed gzip stream.
func TestGzipResponseReadFailure(t *testing.T) {
	sentinel := errors.New("synthetic response read failure")
	member := gzipResponseBytes(t, []byte(compressedResponseFixture))
	response := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Encoding": []string{"gzip"}},
		Body: io.NopCloser(io.MultiReader(
			bytes.NewReader(member[:10]),
			iotest.ErrReader(sentinel),
		)),
	}
	_, err := decode[string](response, 1<<10, defaultMaxResponseTokens, defaultMaxResponseArrayItems, 0, "")
	if _, ok := errors.AsType[*api.TransportError](err); !ok || !errors.Is(err, sentinel) {
		t.Fatalf("gzip read error = %#v, want transport error retaining the original cause", err)
	}
}

// gzipResponseBytes returns one complete gzip member for a synthetic HTTP
// response and fails the test if compression cannot finish.
func gzipResponseBytes(t *testing.T, body []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
