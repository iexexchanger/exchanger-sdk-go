package exchanger

import (
	"cmp"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultMaxRequestBytes is the default budget for a complete JSON request,
// including any whitespace preserved when replaying a saved document.
const DefaultMaxRequestBytes int64 = 1 << 20

// Config binds a client to one origin. Leave APIKey and Secret empty for
// anonymous access or supply both as issued. Locale is the default X-Locale
// value. Timeout includes reading the response and defaults to 30 seconds.
//
// Zero limits select defaults of 1 MiB for JSON, 16 MiB per file and 8 MiB
// each for the encoded and decoded response. Responses may contain one million
// JSON tokens and 10,000 elements per array. Query strings allow 1,000 pairs
// and 64 KiB after RFC 3986 encoding.
type Config struct {
	// BaseURL is an HTTPS origin, such as https://exchange.example.
	// The SDK appends /api/v3 and the selected operation's path.
	BaseURL string
	APIKey  string
	Secret  string
	Locale  string
	Timeout time.Duration

	// AllowInsecureLoopback permits HTTP only on numeric loopback addresses.
	// Use this solely for local development and isolated tests.
	AllowInsecureLoopback bool

	// Transport is optional. Standard transports are cloned and constrained
	// to a single HTTP/1.1 attempt. A custom RoundTripper must respect context
	// cancellation, avoid retries and redirects, and return the wire body.
	Transport http.RoundTripper

	MaxRequestBytes       int64
	MaxUploadBytes        int64
	MaxResponseBytes      int64
	MaxResponseTokens     int
	MaxResponseArrayItems int
	MaxQueryPairs         int
	MaxQueryBytes         int
}

// String includes safe byte limits for debugging without rendering caller
// strings or inspecting potentially credential-bearing transport settings.
func (c Config) String() string {
	return fmt.Sprintf("exchanger.Config{[redacted] MaxRequestBytes:%d MaxResponseBytes:%d}", c.MaxRequestBytes, c.MaxResponseBytes)
}

// Format prevents unsupported diagnostic verbs from bypassing the redaction
// applied by String, including for an invalid configuration.
func (c Config) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, c.String())
}

// MarshalJSON produces a diagnostic string. Configuration serialization is
// deliberately unsuitable for storing credentials or reconstructing a client.
func (c Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(c.String())
}

var (
	localePattern      = regexp.MustCompile(`^[A-Za-z0-9]+([-_][A-Za-z0-9]+)*$`)
	tokenPattern       = regexp.MustCompile(`^[!-~]+$`)
	correlationPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	keyPattern         = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,191}$`)
)

// validLocale accepts a bounded language tag or an empty value to leave
// language selection to the server.
func validLocale(value string) bool {
	return value == "" || (len(value) <= 64 && localePattern.MatchString(value))
}

// origin rejects any URL component that could change the request target
// or transport credentials. Plaintext origins may never depend on DNS.
func (c Config) origin() (string, error) {
	invalid := validationError("BaseURL must be an HTTPS origin without credentials, path, query or fragment")
	if len(c.BaseURL) > 2048 || strings.ContainsAny(c.BaseURL, "?#%\\") {
		return "", invalid
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Path != "" && u.Path != "/") || strings.HasSuffix(u.Host, ":") {
		return "", invalid
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return "", invalid
		}
	}
	if u.Scheme != "https" {
		addr, err := netip.ParseAddr(u.Hostname())
		if u.Scheme != "http" || !c.AllowInsecureLoopback || err != nil || !addr.IsLoopback() {
			return "", invalid
		}
	}
	return u.Scheme + "://" + u.Host, nil
}

// newSession validates client-wide settings without contacting the origin.
// Invalid credentials, locale tags, duration or limits return a ValidationError.
// Each client owns its defaults and shares no cancellation or signature state.
func newSession(config Config) (*session, error) {
	origin, err := config.origin()
	if err != nil {
		return nil, err
	}
	if (config.APIKey == "") != (config.Secret == "") || len(config.APIKey) > 8192 ||
		(config.APIKey != "" && (!tokenPattern.MatchString(config.APIKey) || strings.TrimSpace(config.Secret) == "")) {
		return nil, validationError("APIKey and Secret must be supplied together as valid credentials")
	}
	if !validLocale(config.Locale) {
		return nil, validationError("invalid default locale")
	}
	if config.Timeout < 0 {
		return nil, validationError("timeout must be positive")
	}
	if config.MaxRequestBytes < 0 || config.MaxUploadBytes < 0 || config.MaxResponseBytes < 0 ||
		config.MaxRequestBytes >= math.MaxInt || config.MaxUploadBytes >= math.MaxInt || config.MaxResponseBytes >= math.MaxInt {
		return nil, validationError("invalid byte limit")
	}
	if config.MaxResponseTokens < 0 || config.MaxResponseArrayItems < 0 || config.MaxQueryPairs < 0 || config.MaxQueryBytes < 0 {
		return nil, validationError("invalid query or response limit")
	}

	config.Timeout = cmp.Or(config.Timeout, 30*time.Second)
	config.MaxRequestBytes = cmp.Or(config.MaxRequestBytes, DefaultMaxRequestBytes)
	config.MaxUploadBytes = cmp.Or(config.MaxUploadBytes, 16<<20)
	config.MaxResponseBytes = cmp.Or(config.MaxResponseBytes, 8<<20)
	config.MaxResponseTokens = cmp.Or(config.MaxResponseTokens, 1_000_000)
	config.MaxResponseArrayItems = cmp.Or(config.MaxResponseArrayItems, 10_000)
	config.MaxQueryPairs = cmp.Or(config.MaxQueryPairs, 1_000)
	config.MaxQueryBytes = cmp.Or(config.MaxQueryBytes, 64<<10)

	transport := config.Transport
	if transport == nil {
		transport = &http.Transport{TLSHandshakeTimeout: 10 * time.Second}
	}
	if standard, ok := transport.(*http.Transport); ok {
		if standard == nil {
			return nil, validationError("nil HTTP transport")
		}
		transport = singleAttempt(standard)
	}
	return &session{origin: origin, config: config, transport: transport}, nil
}

// singleAttempt avoids implicit retries on stale pooled connections and
// HTTP/2 streams. Retrying a signed request requires a new nonce and HMAC.
func singleAttempt(base *http.Transport) *http.Transport {
	transport := base.Clone()
	transport.DisableKeepAlives = true
	transport.DisableCompression = true
	transport.ForceAttemptHTTP2 = false
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetHTTP1(true)
	transport.TLSNextProto = nil
	if transport.TLSClientConfig == nil {
		transport.TLSClientConfig = &tls.Config{}
	}
	transport.TLSClientConfig.NextProtos = []string{"http/1.1"}
	if transport.MaxResponseHeaderBytes <= 0 {
		transport.MaxResponseHeaderBytes = 64 << 10
	}
	return transport
}
