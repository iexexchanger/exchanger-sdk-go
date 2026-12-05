package exchanger

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultTimeout = 30 * time.Second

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
	// AllowInsecureLoopback permits HTTP for local development on loopback.
	AllowInsecureLoopback bool
	// Transport optionally replaces the default HTTP transport. It must be safe
	// for concurrent use and preserve the signed request on the configured origin.
	// It must avoid replaying requests after they may have reached that origin.
	Transport http.RoundTripper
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
