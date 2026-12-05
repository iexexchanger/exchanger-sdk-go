package exchanger

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultTimeout = 30 * time.Second
const redactedCredential = "[redacted]"

// Config identifies one installation and supplies credentials for its private API.
// Leave both credential fields empty to use the public API.
type Config struct {
	// Origin is the installation origin, including scheme and an optional port.
	Origin string
	// BearerToken is the API token issued by the installation.
	BearerToken string
	// HMACSecret is the exact request signing secret issued with the API token.
	HMACSecret string
	// Locale selects an installation-supported locale through X-Locale when set.
	Locale string
	// Timeout limits each request, including reading its response. Zero uses 30 seconds.
	Timeout time.Duration
	// MaxResponseBytes limits the HTTP response body before JSON decoding. Zero
	// uses 16 MiB; choose a larger value when an installation returns a larger
	// catalog, or a smaller value when the application has a tighter memory budget.
	MaxResponseBytes int64
	// MaxResponseTokens limits JSON collection nodes, keys, and values before
	// any typed response is decoded. Zero uses 100,000 tokens.
	MaxResponseTokens int64
	// MaxUploadBytes limits the original file bytes before multipart framing or
	// transmission. Zero uses 64 MiB. Increase this only when the
	// installation permits larger uploads and the caller has enough memory.
	MaxUploadBytes int64
	// MaxRequestBytes limits a JSON request before serialization and dispatch.
	// Zero uses 4 MiB. Increase it only when the installation accepts larger
	// JSON bodies and the application has sufficient memory. Typed values also
	// have fixed depth and node budgets before encoding.
	MaxRequestBytes int64
	// MaxQueryPairs limits the flattened query parameters. Zero uses 1,024.
	MaxQueryPairs int
	// MaxQueryBytes limits the encoded query string. Zero uses 64 KiB.
	MaxQueryBytes int64
	// AllowInsecureLoopback permits HTTP for local development on loopback.
	AllowInsecureLoopback bool
	// Transport optionally replaces the default HTTP transport. It must be safe
	// for concurrent use and preserve the signed request on the configured origin.
	// It must avoid replaying requests after they may have reached that origin.
	Transport http.RoundTripper
}

// String formats configuration without disclosing reusable API credentials.
// Logging credential fields individually remains the caller's responsibility.
func (config Config) String() string {
	return fmt.Sprintf(
		"exchanger.Config{Origin:%q, BearerToken:[redacted], HMACSecret:[redacted], "+
			"Locale:%q, Timeout:%s, MaxResponseBytes:%d, MaxResponseTokens:%d, MaxUploadBytes:%d, MaxRequestBytes:%d, "+
			"MaxQueryPairs:%d, MaxQueryBytes:%d, AllowInsecureLoopback:%t, Transport:%T}",
		config.safeField(config.Origin), config.safeField(config.Locale), config.Timeout,
		config.MaxResponseBytes, config.MaxResponseTokens, config.MaxUploadBytes, config.MaxRequestBytes, config.MaxQueryPairs,
		config.MaxQueryBytes, config.AllowInsecureLoopback, config.Transport,
	)
}

// GoString keeps Go-syntax diagnostic formatting from exposing the credentials.
func (config Config) GoString() string {
	return config.String()
}

// LogValue redacts credentials when Config is passed to the standard
// structured logger as an attribute value.
func (config Config) LogValue() slog.Value {
	return slog.StringValue(config.String())
}

// MarshalJSON serializes only safe configuration values. Credential fields are
// always redacted, so JSON diagnostics cannot become a reusable credential
// source. Load actual credentials from a secret store when reconstructing Config.
func (config Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Origin                string        `json:"Origin"`
		BearerToken           string        `json:"BearerToken"`
		HMACSecret            string        `json:"HMACSecret"`
		Locale                string        `json:"Locale"`
		Timeout               time.Duration `json:"Timeout"`
		MaxResponseBytes      int64         `json:"MaxResponseBytes"`
		MaxResponseTokens     int64         `json:"MaxResponseTokens"`
		MaxUploadBytes        int64         `json:"MaxUploadBytes"`
		MaxRequestBytes       int64         `json:"MaxRequestBytes"`
		MaxQueryPairs         int           `json:"MaxQueryPairs"`
		MaxQueryBytes         int64         `json:"MaxQueryBytes"`
		AllowInsecureLoopback bool          `json:"AllowInsecureLoopback"`
		Transport             string        `json:"Transport"`
	}{
		Origin:                config.safeField(config.Origin),
		BearerToken:           redactedCredential,
		HMACSecret:            redactedCredential,
		Locale:                config.safeField(config.Locale),
		Timeout:               config.Timeout,
		MaxResponseBytes:      config.MaxResponseBytes,
		MaxResponseTokens:     config.MaxResponseTokens,
		MaxUploadBytes:        config.MaxUploadBytes,
		MaxRequestBytes:       config.MaxRequestBytes,
		MaxQueryPairs:         config.MaxQueryPairs,
		MaxQueryBytes:         config.MaxQueryBytes,
		AllowInsecureLoopback: config.AllowInsecureLoopback,
		Transport:             fmt.Sprintf("%T", config.Transport),
	})
}

// safeField also protects public fields when a caller accidentally embeds a
// credential in an origin or locale before Config is validated.
func (config Config) safeField(value string) string {
	if config.BearerToken != "" && strings.Contains(value, config.BearerToken) {
		return redactedCredential
	}
	if config.HMACSecret != "" && strings.Contains(value, config.HMACSecret) {
		return redactedCredential
	}
	return value
}

// parseOrigin validates the installation authority before credentials are used.
func parseOrigin(origin string, allowInsecureLoopback bool) (url.URL, error) {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawPath != "" ||
		parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(origin, "#") {
		return url.URL{}, errors.New("exchanger: origin must contain only the scheme, host and optional port")
	}

	host := parsed.Hostname()
	ip := net.ParseIP(host)
	isLoopback := strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && allowInsecureLoopback && isLoopback) {
		return url.URL{}, errors.New("exchanger: origin must use HTTPS unless loopback HTTP is explicitly enabled")
	}

	parsed.Path = ""
	return *parsed, nil
}

// validHeaderValue reports whether the value can be sent without whitespace
// normalization or HTTP control characters.
func validHeaderValue(value string) bool {
	for _, char := range value {
		if char < 0x21 || char > 0x7e {
			return false
		}
	}
	return true
}
