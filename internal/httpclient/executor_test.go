package httpclient

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// failingRoundTripper returns a local failure after the SDK has prepared and
// signed the request, without sending its sensitive query to a remote service.
type failingRoundTripper struct {
	cause error
}

// RoundTrip returns the synthetic failure without making a network request.
func (transport failingRoundTripper) RoundTrip(_ *http.Request) (*http.Response, error) {
	return nil, transport.cause
}

// TestTransportErrorRemovesRequestURL verifies that net/http's URL wrappers
// cannot expose sensitive query filters through diagnostics or error unwrapping.
func TestTransportErrorRemovesRequestURL(t *testing.T) {
	const email = "synthetic-personal-email@example.test"
	const wallet = "synthetic-private-wallet-678"
	sentinel := errors.New("synthetic transport failure")
	origin, err := url.Parse("https://example.test")
	if err != nil {
		t.Fatal(err)
	}
	executor := New(Config{
		Origin: *origin, Token: "synthetic-token", Secret: "synthetic-secret",
		Timeout: time.Second,
		Transport: failingRoundTripper{cause: &url.Error{
			Op: "Get", URL: "https://example.test/private?wallet=" + wallet, Err: sentinel,
		}},
	})
	_, err = Do[map[string]any](t.Context(), executor, Request{
		Method: http.MethodGet, Path: "/private/exchange/orders", Signed: true,
		Query: api.Query{"filter": map[string]string{"email": email, "wallet": wallet}},
	})
	if err == nil || !errors.Is(err, sentinel) {
		t.Fatalf("transport error = %v, want the original failure in its unwrap chain", err)
	}
	transportError, ok := errors.AsType[*api.TransportError](err)
	if !ok {
		t.Fatalf("error type = %T, want TransportError", err)
	}
	urlError, ok := errors.AsType[*url.Error](err)
	if !ok || urlError.URL != "" {
		t.Fatalf("outer URL error = %#v, want an empty request URL", urlError)
	}
	inner, ok := urlError.Err.(*url.Error)
	if !ok || inner.URL != "" {
		t.Fatalf("nested URL error = %#v, want an empty request URL", inner)
	}

	var logBuffer bytes.Buffer
	slog.New(slog.NewJSONHandler(&logBuffer, nil)).Info("failed request", "error", err, "cause", transportError.Err)
	serialized, err := json.Marshal(transportError)
	if err != nil {
		t.Fatal(err)
	}
	for name, diagnostic := range map[string]string{
		"error":          fmt.Sprint(transportError.Err),
		"value":          fmt.Sprintf("%v", transportError),
		"expanded":       fmt.Sprintf("%+v", transportError),
		"Go syntax":      fmt.Sprintf("%#v", transportError),
		"JSON":           string(serialized),
		"structured log": logBuffer.String(),
	} {
		if strings.Contains(diagnostic, email) || strings.Contains(diagnostic, wallet) ||
			strings.Contains(diagnostic, url.QueryEscape(email)) {
			t.Errorf("%s exposed a sensitive query: %s", name, diagnostic)
		}
	}
}

// TestSignedHTTP1NegotiatesALPN checks signed requests against a TLS origin
// that advertises HTTP/2 first. The origin must negotiate HTTP/1.1 instead.
func TestSignedHTTP1NegotiatesALPN(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.ProtoMajor != 1 || request.TLS.NegotiatedProtocol != "http/1.1" {
			t.Errorf("signed request used HTTP %s with ALPN %q", request.Proto, request.TLS.NegotiatedProtocol)
		}
		response.Header().Set("Content-Type", "application/json")
		const body = `{"state":0,"message":"OK","result":{"status":"ok"},"meta":{"request_id":"request","correlation_id":"correlation","timestamp":"2026-11-21T18:40:40Z"}}`
		if _, err := io.WriteString(response, body); err != nil {
			t.Error(err)
		}
	}))
	server.EnableHTTP2 = true
	server.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	server.StartTLS()
	t.Cleanup(server.Close)

	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	config := Config{Origin: *origin, Token: "unit-test-token", Secret: "unit-test-secret", Timeout: time.Second}

	untrusted := New(config)
	_, err = Get[map[string]string](t.Context(), untrusted, "/private/ping", true)
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); !ok {
		t.Fatalf("error = %v, want an untrusted certificate error", err)
	}

	trusted := New(config)
	transport := trusted.privateClient.Transport.(*http.Transport)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	transport.TLSClientConfig.RootCAs = roots

	result, err := Get[map[string]string](t.Context(), trusted, "/private/ping", true)
	if transportError, ok := errors.AsType[*api.TransportError](err); ok {
		t.Fatalf("signed transport failed: %v", transportError.Err)
	}
	if err != nil || result.Result["status"] != "ok" {
		t.Fatalf("signed ping = %+v, error = %v", result, err)
	}
}
