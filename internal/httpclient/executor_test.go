package httpclient

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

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
