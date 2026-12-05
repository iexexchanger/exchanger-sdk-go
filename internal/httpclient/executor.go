// Package httpclient prepares, signs and executes iEXExchanger API requests.
package httpclient

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// Config contains the validated settings used by the HTTP executor. Its
// diagnostic formatting and serialization intentionally omit all values.
type Config struct {
	Origin                url.URL
	Token                 string
	Secret                string
	Locale                string
	Timeout               time.Duration
	Transport             http.RoundTripper
	MaxResponseBytes      int64
	MaxResponseTokens     int64
	MaxResponseArrayItems int64
	MaxUploadBytes        int64
	MaxRequestBytes       int64
	MaxQueryPairs         int
	MaxQueryBytes         int64
}

const redactedExecutorConfig = "exchanger HTTP configuration"
const redactedExecutor = "exchanger HTTP executor"

// Format prevents any supported formatting verb from traversing the internal
// configuration and exposing credentials, origin data, or transport state.
func (Config) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, redactedExecutorConfig)
}

// LogValue keeps structured diagnostics from serializing credential fields.
func (Config) LogValue() slog.Value {
	return slog.StringValue(redactedExecutorConfig)
}

// MarshalJSON omits credentials and transport details from diagnostics. The
// internal configuration is intentionally not a persistence format.
func (Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(redactedExecutorConfig)
}

// Executor sends requests to one origin and decodes the common API envelope.
// Its configuration is immutable after construction.
type Executor struct {
	// A pointer prevents fmt's invalid-verb fallback on an enclosing struct
	// from recursively printing the credential-bearing configuration value.
	config        *Config
	publicClient  *http.Client
	privateClient *http.Client
}

// Format prevents formatting from descending into the executor's credential
// copy and caller-provided transport under incompatible fmt verbs.
func (Executor) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, redactedExecutor)
}

// New constructs an executor with bounded response and query defaults. Its
// default private transport uses fresh HTTP/1.1 connections so net/http cannot
// replay a signed request on a reused connection.
func New(config Config) *Executor {
	if config.MaxResponseBytes == 0 {
		config.MaxResponseBytes = defaultMaxResponseBytes
	}
	if config.MaxResponseTokens == 0 {
		config.MaxResponseTokens = defaultMaxResponseTokens
	}
	if config.MaxResponseArrayItems == 0 {
		config.MaxResponseArrayItems = defaultMaxResponseArrayItems
	}
	if config.MaxUploadBytes == 0 {
		config.MaxUploadBytes = defaultMaxUploadBytes
	}
	if config.MaxRequestBytes == 0 {
		config.MaxRequestBytes = DefaultMaxRequestBytes
	}
	if config.MaxQueryPairs == 0 {
		config.MaxQueryPairs = defaultMaxQueryPairs
	}
	if config.MaxQueryBytes == 0 {
		config.MaxQueryBytes = defaultMaxQueryBytes
	}
	publicTransport := config.Transport
	privateTransport := config.Transport
	if config.Transport == nil {
		publicTransport = defaultTransport()

		signedTransport := defaultTransport()
		signedTransport.DisableKeepAlives = true
		protocols := &http.Protocols{}
		protocols.SetHTTP1(true)
		signedTransport.Protocols = protocols
		// Match TLS negotiation to the HTTP/1-only connection policy. Cloning
		// the public transport can carry its HTTP/2 ALPN settings into this one.
		signedTransport.TLSClientConfig = &tls.Config{NextProtos: []string{"http/1.1"}}
		privateTransport = signedTransport
	}

	return &Executor{
		config:        &config,
		publicClient:  newHTTPClient(config.Timeout, publicTransport),
		privateClient: newHTTPClient(config.Timeout, privateTransport),
	}
}

// defaultTransport creates an installation-independent transport with a
// reusable connection pool for public requests.
func defaultTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// newHTTPClient binds the timeout and stops redirects before any credentials
// can be forwarded or a signed path can be replaced.
func newHTTPClient(timeout time.Duration, transport http.RoundTripper) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Request describes an SDK-owned operation. Path is relative to /api/v3 and
// already has its variable segments escaped. A nil Body sends no bytes.
type Request struct {
	Method  string
	Path    string
	Signed  bool
	Query   api.Query
	Body    any
	File    *api.Upload
	Options api.RequestOptions
	// MaxResultItems enforces a documented page size before typed decoding.
	// Zero leaves the result unrestricted by page size.
	MaxResultItems int64
	// MaxResultItemsField names a page array inside an object-shaped result.
	// An empty field applies MaxResultItems to a top-level result array only.
	MaxResultItemsField string
}

const idempotencyHeader = "Idempotency-Key"
const maxLocaleBytes = 64
const maxCorrelationBytes = 128

var (
	idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,191}$`)
	correlationPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	localePattern      = regexp.MustCompile(`^[A-Za-z0-9]+(?:[-_][A-Za-z0-9]+)*$`)
)

// ValidLocale reports whether an optional locale is a bounded ASCII tag with
// alphanumeric subtags separated by single hyphens or underscores.
func ValidLocale(locale string) bool {
	if locale == "" {
		return true
	}
	return len(locale) <= maxLocaleBytes && localePattern.MatchString(locale)
}

// Get executes an empty GET without overriding request options.
func Get[T any](ctx context.Context, executor *Executor, path string, signed bool) (api.Response[T], error) {
	return Do[T](ctx, executor, Request{Method: http.MethodGet, Path: path, Signed: signed})
}

// Do executes one request, preserving the caller's cancellation and the
// wire values used in the HMAC. It returns transport, API or protocol errors
// without retrying writes. A caller recovering a write must reuse its key.
func Do[T any](ctx context.Context, executor *Executor, operation Request) (api.Response[T], error) {
	var result api.Response[T]
	if ctx == nil {
		return result, &api.RequestError{Reason: "request requires a context"}
	}
	if err := ctx.Err(); err != nil {
		return result, &api.TransportError{Err: err}
	}
	if operation.Signed && (executor.config.Token == "" || executor.config.Secret == "") {
		return result, api.ErrMissingCredentials
	}
	locale, err := requestLocale(executor.config.Locale, operation.Options)
	if err != nil {
		return result, err
	}

	key, err := requestKey(operation)
	if err != nil {
		return result, err
	}
	endpoint, err := operationURL(executor.config.Origin, operation.Path, operation.Query,
		executor.config.MaxQueryPairs, executor.config.MaxQueryBytes)
	if err != nil {
		return result, err
	}
	body, err := preparePayload(operation.Body, operation.File, executor.config.MaxUploadBytes, executor.config.MaxRequestBytes)
	if err != nil {
		return result, err
	}

	request, err := http.NewRequestWithContext(ctx, operation.Method, endpoint.String(), body.reader)
	if err != nil {
		return result, &api.RequestError{Reason: "request could not be constructed"}
	}
	request.ContentLength = body.size
	setRequestHeaders(request, locale, operation.Options.CorrelationID, key, body.contentType)

	client := executor.publicClient
	if operation.Signed {
		sign(request, executor.config.Token, executor.config.Secret, body.digest)
		client = executor.privateClient
	}

	response, err := client.Do(request)
	if err != nil {
		return result, &api.TransportError{Err: withoutRequestURL(err)}
	}
	defer response.Body.Close()

	return decode[T](response, executor.config.MaxResponseBytes, executor.config.MaxResponseTokens,
		executor.config.MaxResponseArrayItems, operation.MaxResultItems, operation.MaxResultItemsField)
}

// withoutRequestURL removes the outbound URL from net/http error wrappers.
// Query filters can contain personal or payment data, while the wrapped cause
// is still needed for errors.Is and errors.As to classify the failure.
func withoutRequestURL(err error) error {
	urlError, ok := err.(*url.Error)
	if !ok {
		return err
	}

	safe := *urlError
	safe.URL = ""
	safe.Err = withoutRequestURL(urlError.Err)
	return &safe
}

// operationURL retains pre-escaped path segments and uses the canonical query
// as the actual URI query so the signed parameters cannot drift from the wire.
func operationURL(origin url.URL, path string, query api.Query, maxQueryPairs int, maxQueryBytes int64) (url.URL, error) {
	// Bound the caller-facing path before concatenation, unescaping, splitting,
	// and URL serialization can each allocate another copy of its bytes.
	if len(path) > maxEscapedPathBytes-len("/api/v3") {
		return url.URL{}, &api.RequestError{Reason: "request path exceeds the size limit"}
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "?#") {
		return url.URL{}, &api.RequestError{Reason: "request path must identify an API endpoint"}
	}
	wirePath := "/api/v3" + path
	decodedPath, err := url.PathUnescape(wirePath)
	if err != nil || strings.ContainsAny(decodedPath, "\\\r\n\x00") {
		return url.URL{}, &api.RequestError{Reason: "request path contains invalid escapes or characters"}
	}
	for _, segment := range strings.Split(decodedPath, "/") {
		if segment == "." || segment == ".." {
			return url.URL{}, &api.RequestError{Reason: "request path contains a navigation segment"}
		}
	}

	origin.Path, origin.RawPath = decodedPath, wirePath
	if origin.EscapedPath() != wirePath {
		return url.URL{}, &api.RequestError{Reason: "request path must contain escaped segments"}
	}
	origin.RawQuery, err = canonicalQueryWithLimits(query, maxQueryPairs, maxQueryBytes)
	return origin, err
}

// requestKey validates the caller-owned key before any request can be sent.
// Only the three write operations with a recovery contract require a key.
func requestKey(operation Request) (string, error) {
	key := strings.TrimSpace(operation.Options.IdempotencyKey)
	switch {
	case key != "" && (!operation.Signed || !isWriteMethod(operation.Method) || !idempotencyPattern.MatchString(key)):
		return "", api.ErrInvalidIdempotencyKey
	case key == "" && operation.Options.IdempotencyKey != "":
		return "", api.ErrInvalidIdempotencyKey
	case key == "" && requiresIdempotencyKey(operation):
		return "", api.ErrIdempotencyKeyRequired
	default:
		return key, nil
	}
}

// isWriteMethod reports which HTTP methods the server admits for idempotency.
func isWriteMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// requiresIdempotencyKey identifies writes whose callers must be able to recover.
func requiresIdempotencyKey(operation Request) bool {
	if operation.Method != http.MethodPost {
		return false
	}
	if operation.Path == "/private/exchange/orders" || operation.Path == "/private/partner/payouts" {
		return true
	}
	receiptPath, hasOrderPrefix := strings.CutPrefix(operation.Path, "/private/exchange/orders/")
	order, hasReceiptSuffix := strings.CutSuffix(receiptPath, "/receipts")
	return hasOrderPrefix && hasReceiptSuffix && order != "" && !strings.Contains(order, "/")
}

// requestLocale resolves and validates cheap header inputs before query
// construction, JSON encoding, upload hashing, or network dispatch.
func requestLocale(defaultLocale string, options api.RequestOptions) (string, error) {
	locale := options.Locale
	if locale == "" {
		locale = defaultLocale
	}
	if !ValidLocale(locale) || (options.CorrelationID != "" &&
		(len(options.CorrelationID) > maxCorrelationBytes || !correlationPattern.MatchString(options.CorrelationID))) {
		return "", &api.RequestError{Reason: "locale or correlation identifier contains invalid characters"}
	}
	return locale, nil
}

// setRequestHeaders writes validated protocol, locale, and trace headers.
// Authenticated headers are attached separately by the signer.
func setRequestHeaders(request *http.Request, locale, correlationID, key, contentType string) {
	request.Header.Set("Accept", "application/json")
	// Keep gzip negotiation explicit so the SDK can bound the wire bytes
	// before decompressing either public or signed responses.
	request.Header.Set("Accept-Encoding", "gzip")
	if locale != "" {
		request.Header.Set("X-Locale", locale)
	}
	if correlationID != "" {
		request.Header.Set("X-Correlation-Id", correlationID)
	}
	if key != "" {
		request.Header.Set(idempotencyHeader, key)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
}
