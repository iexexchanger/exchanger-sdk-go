package exchanger

import (
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/iexexchanger/exchanger-sdk-go/api/account"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
	"github.com/iexexchanger/exchanger-sdk-go/api/partner"
	"github.com/iexexchanger/exchanger-sdk-go/api/platform"
	"github.com/iexexchanger/exchanger-sdk-go/api/verification"
	"github.com/iexexchanger/exchanger-sdk-go/api/webhooks"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Client exposes the services configured for one iEXExchanger installation.
// A Client constructed by New can be shared by concurrent callers.
type Client struct {
	platform     *platform.Client
	exchange     *exchange.Client
	orders       *exchange.OrdersClient
	verification *verification.Client
	account      *account.Client
	partner      *partner.Client
	webhooks     *webhooks.Client
}

// Format writes a constant diagnostic so formatting a client never traverses
// service executors that hold reusable API credentials.
func (Client) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "exchanger client")
}

// New validates config and constructs a client. A malformed origin, partial
// credentials, invalid header value, negative timeout, or invalid response,
// upload, or query limit returns an error.
func New(config Config) (*Client, error) {
	origin, err := parseOrigin(config.Origin, config.AllowInsecureLoopback)
	if err != nil {
		return nil, err
	}

	if (config.BearerToken == "") != (config.HMACSecret == "") {
		return nil, errors.New("exchanger: bearer token and HMAC secret must be configured together")
	}
	if !validHeaderValue(config.BearerToken) || !httpclient.ValidLocale(config.Locale) {
		return nil, errors.New("exchanger: invalid bearer token or locale header value")
	}
	if config.Timeout < 0 {
		return nil, errors.New("exchanger: timeout must be non-negative")
	}
	if config.MaxResponseBytes < 0 || config.MaxResponseBytes == math.MaxInt64 {
		return nil, errors.New("exchanger: maximum response size must be non-negative and below the int64 limit")
	}
	if config.MaxUploadBytes < 0 {
		return nil, errors.New("exchanger: maximum upload size must be non-negative")
	}
	if config.MaxUploadBytes == math.MaxInt64 {
		return nil, errors.New("exchanger: maximum upload size must remain below the int64 limit")
	}
	if config.MaxRequestBytes < 0 || config.MaxRequestBytes == math.MaxInt64 {
		return nil, errors.New("exchanger: maximum JSON request size must be non-negative and below the int64 limit")
	}
	if config.MaxResponseTokens < 0 || config.MaxResponseArrayItems < 0 || config.MaxQueryPairs < 0 || config.MaxQueryBytes < 0 {
		return nil, errors.New("exchanger: response complexity and query limits must be non-negative")
	}

	timeout := config.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}

	executor := httpclient.New(httpclient.Config{
		Origin: origin, Token: config.BearerToken, Secret: config.HMACSecret,
		Locale: config.Locale, Timeout: timeout, Transport: config.Transport,
		MaxResponseBytes: config.MaxResponseBytes, MaxResponseTokens: config.MaxResponseTokens,
		MaxResponseArrayItems: config.MaxResponseArrayItems,
		MaxUploadBytes:        config.MaxUploadBytes,
		MaxRequestBytes:       config.MaxRequestBytes,
		MaxQueryPairs:         config.MaxQueryPairs, MaxQueryBytes: config.MaxQueryBytes,
	})

	return &Client{
		platform:     platform.New(executor),
		exchange:     exchange.New(executor),
		orders:       exchange.NewOrders(executor),
		verification: verification.New(executor),
		account:      account.New(executor),
		partner:      partner.New(executor),
		webhooks:     webhooks.New(executor),
	}, nil
}

// Platform returns the client for platform operations and health checks.
func (c *Client) Platform() *platform.Client {
	return c.platform
}

// Exchange returns the service for catalog, quote, and simulation operations.
func (c *Client) Exchange() *exchange.Client {
	return c.exchange
}

// Orders returns the service for order, payment, and receipt operations.
func (c *Client) Orders() *exchange.OrdersClient {
	return c.orders
}

// Verification returns the service for verification and upload intents.
func (c *Client) Verification() *verification.Client {
	return c.verification
}

// Account returns the service for the authenticated profile and reviews.
func (c *Client) Account() *account.Client {
	return c.account
}

// Partner returns the service for partner statistics, referrals, and payouts.
func (c *Client) Partner() *partner.Client {
	return c.partner
}

// Webhooks returns the service for webhook subscriptions, events, and deliveries.
func (c *Client) Webhooks() *webhooks.Client {
	return c.webhooks
}
