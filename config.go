package exchanger

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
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
	// It accepts up to 64 ASCII bytes: alphanumeric subtags separated by one
	// hyphen or underscore.
	Locale string
	// Timeout limits each request, including reading its response. Zero uses 30 seconds.
	Timeout time.Duration
	// MaxResponseBytes limits both compressed wire bytes and decoded response
	// bytes before JSON decoding. Zero uses 16 MiB; raise it when an installation
	// returns a larger catalog or a compressed body larger than this limit.
	MaxResponseBytes int64
	// MaxResponseTokens limits JSON collection nodes, keys, and values before
	// any typed response is decoded. Zero uses 100,000 tokens.
	MaxResponseTokens int64
	// MaxResponseArrayItems bounds each response array before envelope or typed
	// decoding. Zero uses 10,000. Raise it for unpaginated catalogs that
	// legitimately contain more elements; the byte and token limits still apply.
	MaxResponseArrayItems int64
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
	// AllowInsecureLoopback permits HTTP for local development only on numeric
	// loopback IP literals. DNS names, including localhost, remain HTTPS-only.
	AllowInsecureLoopback bool
	// Transport optionally replaces the default HTTP transport. It must be safe
	// for concurrent use and preserve the signed request on the configured origin.
	// It must avoid replaying requests after they may have reached that origin.
	// A transport that decompresses responses itself must enforce a compressed
	// wire-byte limit because the SDK can then see only decoded bytes.
	Transport http.RoundTripper
}

// String formats configuration without disclosing any caller-supplied string.
// Origin and Locale are hidden because they can contain encoded credentials
// before validation. Logging exported fields individually remains unsafe.
func (config Config) String() string {
	return fmt.Sprintf(
		"exchanger.Config{Origin:[redacted], BearerToken:[redacted], HMACSecret:[redacted], "+
			"Locale:[redacted], Timeout:%s, MaxResponseBytes:%d, MaxResponseTokens:%d, MaxResponseArrayItems:%d, MaxUploadBytes:%d, MaxRequestBytes:%d, "+
			"MaxQueryPairs:%d, MaxQueryBytes:%d, AllowInsecureLoopback:%t, Transport:[redacted]}",
		config.Timeout,
		config.MaxResponseBytes, config.MaxResponseTokens, config.MaxResponseArrayItems, config.MaxUploadBytes, config.MaxRequestBytes, config.MaxQueryPairs,
		config.MaxQueryBytes, config.AllowInsecureLoopback,
	)
}

// Format prevents verbs delegated to custom formatters from reflecting over
// credential fields. Go handles invalid %p on a value and invalid %w earlier;
// callers must avoid those formats for Config.
func (config Config) Format(state fmt.State, verb rune) {
	if verb == 'q' {
		_, _ = fmt.Fprintf(state, "%q", config.String())
		return
	}
	_, _ = fmt.Fprint(state, config.String())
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

// MarshalJSON serializes only safe configuration values. All caller-supplied
// strings are redacted because Origin and Locale can contain encoded secrets.
// Load actual credentials from a secret store when reconstructing Config.
func (config Config) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Origin                string        `json:"Origin"`
		BearerToken           string        `json:"BearerToken"`
		HMACSecret            string        `json:"HMACSecret"`
		Locale                string        `json:"Locale"`
		Timeout               time.Duration `json:"Timeout"`
		MaxResponseBytes      int64         `json:"MaxResponseBytes"`
		MaxResponseTokens     int64         `json:"MaxResponseTokens"`
		MaxResponseArrayItems int64         `json:"MaxResponseArrayItems"`
		MaxUploadBytes        int64         `json:"MaxUploadBytes"`
		MaxRequestBytes       int64         `json:"MaxRequestBytes"`
		MaxQueryPairs         int           `json:"MaxQueryPairs"`
		MaxQueryBytes         int64         `json:"MaxQueryBytes"`
		AllowInsecureLoopback bool          `json:"AllowInsecureLoopback"`
		Transport             string        `json:"Transport"`
	}{
		Origin:                redactedCredential,
		BearerToken:           redactedCredential,
		HMACSecret:            redactedCredential,
		Locale:                redactedCredential,
		Timeout:               config.Timeout,
		MaxResponseBytes:      config.MaxResponseBytes,
		MaxResponseTokens:     config.MaxResponseTokens,
		MaxResponseArrayItems: config.MaxResponseArrayItems,
		MaxUploadBytes:        config.MaxUploadBytes,
		MaxRequestBytes:       config.MaxRequestBytes,
		MaxQueryPairs:         config.MaxQueryPairs,
		MaxQueryBytes:         config.MaxQueryBytes,
		AllowInsecureLoopback: config.AllowInsecureLoopback,
		Transport:             redactedCredential,
	})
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
	ip, ipError := netip.ParseAddr(host)
	// A name such as localhost could resolve to a non-loopback address after
	// validation. Numeric IP literals keep the transport destination fixed.
	isLoopback := ipError == nil && ip.Unmap().IsLoopback()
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
