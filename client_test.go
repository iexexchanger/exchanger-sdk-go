package exchanger_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/platform"
)

const fixtureToken = "42|synthetic-ping-token"
const fixtureSecret = "sdk-unit-test-secret"

// TestPublicAndSignedPing verifies the complete wire exchange for each operation.
func TestPublicAndSignedPing(t *testing.T) {
	body := readFixture(t, "ping.json")
	var lock sync.Mutex
	nonces := make(map[string]struct{})
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.RawQuery != "" || request.ContentLength != 0 {
			t.Error("ping must be an empty GET without a query")
		}
		if request.Header.Get("Accept") != "application/json" || request.Header.Get("X-Locale") != "ru" {
			t.Error("missing JSON or locale request header")
		}

		switch request.URL.Path {
		case "/api/v3/ping":
			for _, name := range []string{"Authorization", "X-Api-Signature-Version", "X-Api-Timestamp", "X-Api-Nonce", "X-Api-Signature"} {
				if request.Header.Get(name) != "" {
					t.Errorf("public ping sent %s", name)
				}
			}
		case "/api/v3/private/ping":
			checkSignature(t, request)
			nonce := request.Header.Get("X-Api-Nonce")
			lock.Lock()
			if _, exists := nonces[nonce]; exists {
				t.Error("private ping reused a nonce")
			}
			nonces[nonce] = struct{}{}
			lock.Unlock()
		default:
			t.Errorf("unexpected path: %s", request.URL.Path)
		}
		writeJSON(t, response, http.StatusOK, body)
	}))
	t.Cleanup(server.Close)

	client := localClient(t, server.URL, func(config *exchanger.Config) {
		config.Locale = "ru"
	})
	public, err := client.Platform().Ping(t.Context())
	assertPing(t, public, err)
	for range 2 {
		signed, err := client.Platform().PrivatePing(t.Context())
		assertPing(t, signed, err)
	}
}

// TestPrivatePingRequiresCredentials checks that credential absence is local.
func TestPrivatePingRequiresCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("credential validation must happen before sending a request")
	}))
	t.Cleanup(server.Close)
	client := localClient(t, server.URL, func(config *exchanger.Config) {
		config.BearerToken = ""
		config.HMACSecret = ""
	})

	_, err := client.Platform().PrivatePing(t.Context())
	if !errors.Is(err, api.ErrMissingCredentials) {
		t.Fatalf("error = %v, want missing credentials", err)
	}
}

// TestAPIError verifies the contract error code, localized message and metadata.
func TestAPIError(t *testing.T) {
	body := readFixture(t, "signature-required.json")
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Retry-After", "2")
		writeJSON(t, response, http.StatusUnauthorized, body)
	}))
	t.Cleanup(server.Close)

	_, err := localClient(t, server.URL, nil).Platform().PrivatePing(t.Context())
	apiError, ok := errors.AsType[*api.APIError](err)
	if !ok {
		t.Fatalf("error = %T, want *api.APIError", err)
	}
	if apiError.Code != "signature_required" || apiError.Message != "HMAC signature is required for this API token." ||
		apiError.Metadata.HTTPStatus != http.StatusUnauthorized || apiError.Metadata.RetryAfter != "2" ||
		apiError.Metadata.RequestID != "1b2e3571-013b-4305-bdcf-1d53bb1cdaee" ||
		!strings.Contains(string(apiError.Details), "hmac-sha256-v2") {
		t.Errorf("unexpected error data: %+v", apiError)
	}
}

// TestProtocolErrorPreservesHeaders checks that proxy errors expose the HTTP metadata.
func TestProtocolErrorPreservesHeaders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set("Retry-After", "7")
		response.Header().Set("X-Request-Id", "proxy-request")
		response.WriteHeader(http.StatusServiceUnavailable)
		if _, err := io.WriteString(response, "<html>maintenance</html>"); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	_, err := localClient(t, server.URL, nil).Platform().Ping(t.Context())
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Metadata.HTTPStatus != http.StatusServiceUnavailable ||
		protocolError.Metadata.RetryAfter != "7" || protocolError.Metadata.RequestID != "proxy-request" {
		t.Fatalf("error = %#v, want proxy metadata", err)
	}
}

// TestPingRejectsIncompleteResult checks required fields beyond the envelope.
func TestPingRejectsIncompleteResult(t *testing.T) {
	body := strings.Replace(string(readFixture(t, "ping.json")), `"site_name": "iEXExchanger"`, `"unrelated": "iEXExchanger"`, 1)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		writeJSON(t, response, http.StatusOK, []byte(body))
	}))
	t.Cleanup(server.Close)

	_, err := localClient(t, server.URL, nil).Platform().Ping(t.Context())
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Reason != "invalid ping result" {
		t.Fatalf("error = %#v, want an invalid ping result error", err)
	}
}

// TestRedirectStopsAtConfiguredOrigin checks that neither ping follows redirects.
func TestRedirectStopsAtConfiguredOrigin(t *testing.T) {
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("ping must not contact a redirect destination")
	}))
	t.Cleanup(destination.Close)
	source := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		http.Redirect(response, request, destination.URL, http.StatusTemporaryRedirect)
	}))
	t.Cleanup(source.Close)

	client := localClient(t, source.URL, nil)
	for _, ping := range []func(context.Context) (api.Response[platform.PingResult], error){
		client.Platform().Ping, client.Platform().PrivatePing,
	} {
		_, err := ping(t.Context())
		protocolError, ok := errors.AsType[*api.ProtocolError](err)
		if !ok || protocolError.Metadata.HTTPStatus != http.StatusTemporaryRedirect {
			t.Fatalf("error = %#v, want HTTP 307 response", err)
		}
	}
}

// TestPrivatePingIsNotRetried checks a connection failure after the origin receives the request.
func TestPrivatePingIsNotRetried(t *testing.T) {
	body := readFixture(t, "ping.json")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			writeJSON(t, response, http.StatusOK, body)
			return
		}

		connection, _, err := http.NewResponseController(response).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		if err := connection.Close(); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	client := localClient(t, server.URL, nil)
	first, err := client.Platform().PrivatePing(t.Context())
	assertPing(t, first, err)
	_, err = client.Platform().PrivatePing(t.Context())
	if _, ok := errors.AsType[*api.TransportError](err); !ok || calls.Load() != 2 {
		t.Fatalf("error = %#v, HTTP calls = %d, want one failed attempt after the first ping", err, calls.Load())
	}
}

// TestCancellationAndTimeout checks cancellation before sending and during a request.
func TestCancellationAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		select {
		case <-request.Context().Done():
		case <-time.After(2 * time.Second):
			t.Error("timed-out request was left open")
		}
	}))
	t.Cleanup(server.Close)
	client := localClient(t, server.URL, func(config *exchanger.Config) {
		config.Timeout = 100 * time.Millisecond
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := client.Platform().PrivatePing(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want canceled", err)
	}
	_, err = client.Platform().PrivatePing(t.Context())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
}

// TestInvalidConfig covers inputs that must be rejected before any request is built.
func TestInvalidConfig(t *testing.T) {
	for _, config := range []exchanger.Config{
		{Origin: "https://user:password@example.test"},
		{Origin: "https://example.test/base"},
		{Origin: "https://example.test?"},
		{Origin: "https://example.test#"},
		{Origin: "http://127.0.0.1:12345"},
		{Origin: "http://example.test", AllowInsecureLoopback: true},
		{Origin: "https://example.test", BearerToken: "partial"},
		{Origin: "https://example.test", BearerToken: "a\r\nb", HMACSecret: "synthetic"},
		{Origin: "https://example.test", Locale: "en\r\n"},
		{Origin: "https://example.test", Timeout: -time.Second},
		{Origin: "https://example.test", MaxResponseBytes: -1},
		{Origin: "https://example.test", MaxResponseBytes: math.MaxInt64},
		{Origin: "https://example.test", MaxResponseTokens: -1},
		{Origin: "https://example.test", MaxResponseArrayItems: -1},
		{Origin: "https://example.test", MaxUploadBytes: -1},
		{Origin: "https://example.test", MaxUploadBytes: math.MaxInt64},
		{Origin: "https://example.test", MaxRequestBytes: -1},
		{Origin: "https://example.test", MaxRequestBytes: math.MaxInt64},
		{Origin: "https://example.test", MaxQueryPairs: -1},
		{Origin: "https://example.test", MaxQueryBytes: -1},
	} {
		if _, err := exchanger.New(config); err == nil {
			t.Error("accepted invalid client configuration")
		}
	}
}

// TestInsecureOriginRequiresNumericLoopback ensures that opt-in plaintext
// requests cannot follow a DNS name to a non-loopback destination.
func TestInsecureOriginRequiresNumericLoopback(t *testing.T) {
	for _, origin := range []string{
		"http://localhost:8080",
		"http://LOCALHOST:8080",
		"http://localhost.:8080",
		"http://loopback.example.test:8080",
		"http://127.0.0.1.example.test:8080",
	} {
		_, err := exchanger.New(exchanger.Config{
			Origin: origin, BearerToken: fixtureToken, HMACSecret: fixtureSecret,
			AllowInsecureLoopback: true,
		})
		if err == nil {
			t.Errorf("accepted a plaintext DNS origin: %q", origin)
		}
	}

	for _, origin := range []string{
		"http://127.0.0.1:8080",
		"http://127.12.34.56:8080",
		"http://[::1]:8080",
	} {
		_, err := exchanger.New(exchanger.Config{
			Origin: origin, BearerToken: fixtureToken, HMACSecret: fixtureSecret,
			AllowInsecureLoopback: true,
		})
		if err != nil {
			t.Errorf("rejected a numeric loopback origin %q: %v", origin, err)
		}
	}

	if _, err := exchanger.New(exchanger.Config{Origin: "https://localhost:8080"}); err != nil {
		t.Errorf("rejected a TLS localhost origin: %v", err)
	}
}

// TestConfigDiagnosticsRedactCredentials verifies common diagnostic formats
// cannot turn a Config value into a reusable credential source.
func TestConfigDiagnosticsRedactCredentials(t *testing.T) {
	const token = "synthetic-config-token-never-log"
	const secret = "synthetic-config-secret-never-log"
	config := exchanger.Config{
		Origin: "https://example.test", BearerToken: token, HMACSecret: secret,
		Locale: "en", MaxResponseBytes: 2 << 20,
	}
	var slogOutput bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&slogOutput, nil))
	logger.Info("configured client", "config", config)

	jsonValue, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	jsonPointer, err := json.Marshal(&config)
	if err != nil {
		t.Fatal(err)
	}
	for name, output := range map[string]string{
		"fmt v":          fmt.Sprintf("%v", config),
		"fmt plus v":     fmt.Sprintf("%+v", config),
		"fmt sharp v":    fmt.Sprintf("%#v", config),
		"fmt pointer":    fmt.Sprintf("%+v", &config),
		"fmt pointer Go": fmt.Sprintf("%#v", &config),
		"slog JSON":      slogOutput.String(),
		"JSON value":     string(jsonValue),
		"JSON pointer":   string(jsonPointer),
	} {
		if strings.Contains(output, token) || strings.Contains(output, secret) ||
			!strings.Contains(output, "[redacted]") {
			t.Errorf("%s exposed a credential or omitted redaction: %s", name, output)
		}
	}

	// An invalid, unconstructed Config can still be logged during validation.
	// Public fields must not repeat an accidentally embedded credential.
	config.Origin = "https://" + token + ".example.test"
	config.Locale = secret
	contaminatedJSON, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{config.String(), string(contaminatedJSON)} {
		if strings.Contains(output, token) || strings.Contains(output, secret) {
			t.Errorf("configuration diagnostic repeated an embedded credential: %s", output)
		}
	}
}

// TestConfigDiagnosticsHideEncodedCallerStrings verifies that fmt never falls
// back to reflection and that origin, locale, and transport diagnostics cannot
// repeat even reversibly encoded credentials from an invalid configuration.
func TestConfigDiagnosticsHideEncodedCallerStrings(t *testing.T) {
	const token = "42|synthetic-config-token-never-log"
	const secret = "synthetic-config-secret-never-log"
	encodedToken := url.QueryEscape(token)
	hexSecret := hex.EncodeToString([]byte(secret))
	base64Token := base64.StdEncoding.EncodeToString([]byte(token))
	base64Secret := base64.StdEncoding.EncodeToString([]byte(secret))
	origin := "https://" + encodedToken + ".example.test/" + hexSecret
	locale := base64Token + "." + base64Secret
	config := exchanger.Config{
		Origin: origin, Locale: locale, BearerToken: token, HMACSecret: secret,
		MaxResponseBytes: 4096, MaxRequestBytes: 2048, Transport: http.DefaultTransport,
	}

	valueJSON, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	pointerJSON, err := json.Marshal(&config)
	if err != nil {
		t.Fatal(err)
	}
	nestedJSON, err := json.Marshal(struct{ Config exchanger.Config }{Config: config})
	if err != nil {
		t.Fatal(err)
	}
	var logOutput bytes.Buffer
	slog.New(slog.NewJSONHandler(&logOutput, nil)).Info("configuration", "value", config, "pointer", &config)

	outputs := map[string]string{
		"String":        config.String(),
		"GoString":      config.GoString(),
		"fmt value":     fmt.Sprintf("%v", config),
		"fmt fields":    fmt.Sprintf("%+v", config),
		"fmt Go":        fmt.Sprintf("%#v", config),
		"fmt decimal":   fmt.Sprintf("%d", config),
		"fmt float":     fmt.Sprintf("%f", config),
		"fmt boolean":   fmt.Sprintf("%t", config),
		"fmt string":    fmt.Sprintf("%s", config),
		"fmt quote":     fmt.Sprintf("%q", config),
		"fmt hex":       fmt.Sprintf("%x", config),
		"fmt pointer":   fmt.Sprintf("%d", &config),
		"fmt nested":    fmt.Sprintf("%d", struct{ Config exchanger.Config }{Config: config}),
		"fmt nested Go": fmt.Sprintf("%#v", struct{ Config exchanger.Config }{Config: config}),
		"slog JSON":     logOutput.String(),
		"JSON value":    string(valueJSON),
		"JSON pointer":  string(pointerJSON),
		"JSON nested":   string(nestedJSON),
	}
	for name, output := range outputs {
		if !strings.Contains(output, "[redacted]") || strings.Contains(output, origin) ||
			strings.Contains(output, locale) || strings.Contains(output, token) || strings.Contains(output, secret) ||
			strings.Contains(output, encodedToken) || strings.Contains(output, hexSecret) ||
			strings.Contains(output, base64Token) || strings.Contains(output, base64Secret) {
			t.Errorf("%s exposed a caller string or omitted redaction: %s", name, output)
		}
	}
	// fmt handles %p on pointers before calling Formatter. The resulting
	// address is safe, although an invalid %p on a struct value is a Go fmt
	// limitation and can reflect its public fields.
	pointerAddress := fmt.Sprintf("%p", &config)
	if strings.Contains(pointerAddress, token) || strings.Contains(pointerAddress, secret) ||
		strings.Contains(pointerAddress, origin) || strings.Contains(pointerAddress, locale) {
		t.Fatalf("pointer address exposed configuration data: %s", pointerAddress)
	}
	if config.Origin != origin || config.Locale != locale || config.BearerToken != token || config.HMACSecret != secret {
		t.Fatal("diagnostic formatting changed the configuration used for requests")
	}
	if !strings.Contains(config.String(), "MaxResponseBytes:4096") ||
		!strings.Contains(config.String(), "MaxRequestBytes:2048") {
		t.Fatal("safe numeric configuration was lost from diagnostics")
	}
}

// checkSignature verifies private ping headers independently of the SDK signer.
func checkSignature(t *testing.T, request *http.Request) {
	t.Helper()

	timestamp := request.Header.Get("X-Api-Timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	age := time.Since(time.Unix(seconds, 0))
	if err != nil || age < -time.Second || age > time.Minute {
		t.Errorf("timestamp is not a current Unix timestamp: %q", timestamp)
	}
	nonce := request.Header.Get("X-Api-Nonce")
	if len(nonce) < 8 || request.Header.Get("X-Api-Signature-Version") != "v2" ||
		request.Header.Get("Authorization") != "Bearer "+fixtureToken {
		t.Error("private ping did not send valid authentication headers")
	}

	const emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	canonical := "v2\nGET\n/api/v3/private/ping\n\n" + emptySHA256 + "\n" + timestamp + "\n" + nonce + "\n"
	digest := hmac.New(sha256.New, []byte(fixtureSecret))
	digest.Write([]byte(canonical))
	if got := request.Header.Get("X-Api-Signature"); got != "sha256="+hex.EncodeToString(digest.Sum(nil)) {
		t.Error("private ping signature did not match the wire request")
	}
}

// localClient creates a client for an isolated HTTP test server.
func localClient(t *testing.T, origin string, customize func(*exchanger.Config)) *exchanger.Client {
	t.Helper()
	config := exchanger.Config{
		Origin: origin, BearerToken: fixtureToken, HMACSecret: fixtureSecret, AllowInsecureLoopback: true,
	}
	if customize != nil {
		customize(&config)
	}
	client, err := exchanger.New(config)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// assertPing verifies the values and tracing metadata in the official ping example.
func assertPing(t *testing.T, response api.Response[platform.PingResult], err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if response.Result.Status != "ok" || response.Result.SiteName != "iEXExchanger" ||
		response.Result.Time.Format(time.RFC3339) != "2026-11-21T21:40:40+03:00" ||
		response.Message != "OK" || response.Metadata.HTTPStatus != http.StatusOK ||
		response.Metadata.RequestID != "ccdd84f4-2195-410f-96fe-6faff1e73a46" ||
		response.Metadata.CorrelationID != response.Metadata.RequestID ||
		response.Metadata.Timestamp.Format(time.RFC3339Nano) != "2026-11-21T18:40:40.613566Z" {
		t.Fatalf("unexpected ping response: %+v", response)
	}
}

// readFixture opens a pinned OpenAPI example from the test fixtures.
func readFixture(t *testing.T, filename string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/contract/" + filename)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// writeJSON responds with a test fixture under the specified HTTP status.
func writeJSON(t *testing.T, response http.ResponseWriter, status int, body []byte) {
	t.Helper()
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	if _, err := response.Write(body); err != nil {
		t.Error(err)
	}
}
