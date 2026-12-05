package webhooks

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strconv"
)

// Endpoint identifies a webhook subscription, its configuration and delivery summary.
// Secret is available only after creation or rotation. Store it securely.
// Diagnostic formatting and JSON serialization redact the one-time value and
// URL, whose query string may contain a receiver credential.
type Endpoint struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	URL               string   `json:"url"`
	Events            []string `json:"events"`
	Status            string   `json:"status"`
	SigningAlgorithm  string   `json:"signing_algorithm"`
	PayloadVersion    string   `json:"payload_version"`
	SecretFingerprint *string  `json:"secret_fingerprint"`
	Secret            *string  `json:"secret,omitempty"`
	FailureCount      int      `json:"failure_count"`
	LastDeliveryAt    *string  `json:"last_delivery_at"`
	LastSuccessAt     *string  `json:"last_success_at"`
	LastFailureAt     *string  `json:"last_failure_at"`
	CreatedAt         *string  `json:"created_at"`
	UpdatedAt         *string  `json:"updated_at"`
}

// SigningSecret returns the one-time signing secret from a create or rotation
// receipt. The caller must store this value in a secret store before returning
// control; subsequent endpoint reads do not include it.
func (endpoint Endpoint) SigningSecret() (string, bool) {
	if endpoint.Secret == nil {
		return "", false
	}
	return *endpoint.Secret, true
}

// MarshalJSON redacts the signing secret and destination URL. It is intended
// for diagnostics; use the exported fields explicitly for application logic.
func (endpoint Endpoint) MarshalJSON() ([]byte, error) {
	type endpointJSON Endpoint
	safe := endpointJSON(endpoint)
	if safe.URL != "" {
		safe.URL = "[redacted]"
	}
	if safe.Secret != nil {
		redacted := "[redacted]"
		safe.Secret = &redacted
	}
	return json.Marshal(safe)
}

// String formats an endpoint without disclosing its secret or destination URL.
func (endpoint Endpoint) String() string {
	encoded, err := endpoint.MarshalJSON()
	if err != nil {
		return "webhooks.Endpoint{URL:[redacted], Secret:[redacted]}"
	}
	return string(encoded)
}

// GoString also redacts the secret and URL in Go-syntax diagnostics.
func (endpoint Endpoint) GoString() string {
	return endpoint.String()
}

// LogValue redacts the secret and URL in standard structured logs.
func (endpoint Endpoint) LogValue() slog.Value {
	return slog.StringValue(endpoint.String())
}

// Format writes only the redacted endpoint for fmt verbs delegated to custom
// formatters. The signing secret is a pointer, so fmt's special %p handling
// cannot print it.
func (endpoint Endpoint) Format(state fmt.State, verb rune) {
	formatSecretSafe(state, verb, endpoint.String())
}

// formatSecretSafe writes a redacted diagnostic without formatting the original
// secret-bearing value again. The quoted verb keeps its usual string meaning.
func formatSecretSafe(state fmt.State, verb rune, diagnostic string) {
	if verb == 'q' {
		diagnostic = strconv.Quote(diagnostic)
	}
	_, _ = io.WriteString(state, diagnostic)
}

// CreateRequest describes a destination and the events it receives. A supplied
// PayloadVersion must be v2. The server validates destinations and event names.
type CreateRequest struct {
	Name           string   `json:"name"`
	URL            string   `json:"url"`
	Events         []string `json:"events"`
	PayloadVersion string   `json:"payload_version,omitempty"`
}

// UpdateRequest supplies only the subscription fields to change.
type UpdateRequest struct {
	Name           *string   `json:"name,omitempty"`
	URL            *string   `json:"url,omitempty"`
	Events         *[]string `json:"events,omitempty"`
	Status         *string   `json:"status,omitempty"`
	PayloadVersion *string   `json:"payload_version,omitempty"`
}

// TestRequest selects an endpoint, sample event and optional JSON object used as
// test data. The delivered event type remains api.test.
type TestRequest struct {
	EndpointID *string         `json:"endpoint_id,omitempty"`
	EventType  string          `json:"event_type,omitempty"`
	Payload    json.RawMessage `json:"payload,omitempty"`
}

// CatalogItem associates a machine-readable event name with its localized title.
type CatalogItem struct {
	Event string `json:"event"`
	Title string `json:"title"`
}

// ListResult contains subscriptions, available event names and subscription limits.
type ListResult struct {
	Endpoints []Endpoint     `json:"endpoints"`
	Events    []CatalogItem  `json:"events"`
	Limits    map[string]int `json:"limits"`
}

// EndpointResult wraps a single subscription.
type EndpointResult struct {
	Endpoint Endpoint `json:"endpoint"`
}

// DeleteResult identifies the revoked subscription.
type DeleteResult struct {
	Deleted bool   `json:"deleted"`
	ID      string `json:"id"`
}

// TestEvent reports the queued event and its tracing identifiers.
type TestEvent struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Status        string `json:"status"`
	RequestID     string `json:"request_id"`
	CorrelationID string `json:"correlation_id"`
}

// TestDelivery describes a scheduled test delivery without its HTTP exchange.
type TestDelivery struct {
	ID                 string  `json:"id"`
	Status             string  `json:"status"`
	EndpointID         *string `json:"endpoint_id"`
	PayloadVersion     string  `json:"payload_version"`
	SignatureVersion   string  `json:"signature_version"`
	RetryBlockedReason *string `json:"retry_blocked_reason"`
}

// TestResult reports the test event and deliveries scheduled for it.
type TestResult struct {
	Event      TestEvent      `json:"event"`
	Deliveries []TestDelivery `json:"deliveries"`
}

// Event is an event record from the Delivery Center. The compact payload and
// resource projections are kept as JSON to preserve installation extensions.
type Event struct {
	ID              string          `json:"id"`
	Type            string          `json:"type"`
	Resource        json.RawMessage `json:"resource"`
	Status          string          `json:"status"`
	RequestID       *string         `json:"request_id"`
	CorrelationID   *string         `json:"correlation_id"`
	IdempotencyKey  *string         `json:"idempotency_key"`
	Payload         json.RawMessage `json:"payload"`
	DeliveriesCount int             `json:"deliveries_count"`
	Deliveries      []Delivery      `json:"deliveries,omitempty"`
	AvailableAt     *string         `json:"available_at"`
	DispatchedAt    *string         `json:"dispatched_at"`
	CompletedAt     *string         `json:"completed_at"`
	CreatedAt       *string         `json:"created_at"`
	UpdatedAt       *string         `json:"updated_at"`
}

// Delivery records the public diagnostics of an outbound delivery.
type Delivery struct {
	ID                 string          `json:"id"`
	Status             string          `json:"status"`
	Attempt            int             `json:"attempt"`
	PayloadVersion     *string         `json:"payload_version"`
	SignatureVersion   *string         `json:"signature_version"`
	RetryBlockedReason *string         `json:"retry_blocked_reason"`
	Endpoint           json.RawMessage `json:"endpoint"`
	Event              json.RawMessage `json:"event"`
	Request            json.RawMessage `json:"request"`
	Response           json.RawMessage `json:"response"`
	Error              json.RawMessage `json:"error"`
	Attempts           []Attempt       `json:"attempts,omitempty"`
	NextRetryAt        *string         `json:"next_retry_at"`
	DeliveredAt        *string         `json:"delivered_at"`
	CreatedAt          *string         `json:"created_at"`
	UpdatedAt          *string         `json:"updated_at"`
}

// Attempt contains sanitized diagnostics for an individual HTTP delivery attempt.
type Attempt struct {
	Attempt        int     `json:"attempt"`
	Status         string  `json:"status"`
	ResponseStatus *int    `json:"response_status"`
	ErrorCode      *string `json:"error_code"`
	DurationMS     *int    `json:"duration_ms"`
	StartedAt      string  `json:"started_at"`
	FinishedAt     *string `json:"finished_at"`
	NextRetryAt    *string `json:"next_retry_at"`
}

// EventsResult holds one page of webhook events.
type EventsResult struct {
	Events []Event `json:"events"`
}

// EventResult wraps an event and its associated deliveries.
type EventResult struct {
	Event Event `json:"event"`
}

// DeliveriesResult holds one page of delivery records.
type DeliveriesResult struct {
	Deliveries []Delivery `json:"deliveries"`
}

// DeliveryResult wraps an individual delivery record.
type DeliveryResult struct {
	Delivery Delivery `json:"delivery"`
}
