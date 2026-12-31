package exchanger

import (
	"encoding/json"
)

// WebhookEndpoint describes the callback address, events and recent delivery
// health of a subscription.
//
// Its secret fingerprint identifies the key without providing signing material.
type WebhookEndpoint struct {
	nonBody
	PayloadVersion    string   `json:"payload_version"`
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	URL               string   `json:"url"`
	Events            []string `json:"events"`
	Status            string   `json:"status"`
	SigningAlgorithm  string   `json:"signing_algorithm"`
	SecretFingerprint *string  `json:"secret_fingerprint"`
	FailureCount      int64    `json:"failure_count"`
	LastDeliveryAt    *string  `json:"last_delivery_at"`
	LastSuccessAt     *string  `json:"last_success_at"`
	LastFailureAt     *string  `json:"last_failure_at"`
	CreatedAt         *string  `json:"created_at"`
	UpdatedAt         *string  `json:"updated_at"`
}

// WebhookEventCatalogItem pairs a subscription event name with a human-readable
// title.
//
// Send the event name when configuring a destination.
type WebhookEventCatalogItem struct {
	Event string `json:"event"`
	Title string `json:"title"`
}

// SubscriptionList combines webhook destinations, supported event names and
// subscription limits.
//
// Review the event catalog before adding another destination.
type SubscriptionList struct {
	confidential
	Endpoints []WebhookEndpoint         `json:"endpoints"`
	Events    []WebhookEventCatalogItem `json:"events"`
	Limits    json.RawMessage           `json:"limits"`
}

// WebhookTestResultEvent provides the identifier and trace values for a sample
// notification.
//
// Correlate these values with the test receiver before enabling real events.
type WebhookTestResultEvent struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	Status        string `json:"status"`
	RequestID     string `json:"request_id"`
	CorrelationID string `json:"correlation_id"`
}

// WebhookTestResultDelivery identifies a delivery scheduled for a sample event.
//
// Use its delivery ID to inspect the receiver's response or diagnose a blocked
// retry.
type WebhookTestResultDelivery struct {
	PayloadVersion     string          `json:"payload_version"`
	SignatureVersion   string          `json:"signature_version"`
	RetryBlockedReason json.RawMessage `json:"retry_blocked_reason"`
	ID                 string          `json:"id"`
	Status             string          `json:"status"`
	EndpointID         string          `json:"endpoint_id"`
}

// WebhookTestResult links a sample event to its scheduled deliveries.
//
// Inspect the individual delivery attempts to confirm the receiver actually
// acknowledged the sample.
type WebhookTestResult struct {
	Event      WebhookTestResultEvent      `json:"event"`
	Deliveries []WebhookTestResultDelivery `json:"deliveries"`
}

// EndpointResult combines a subscription record with any signing material returned
// on this operation.
//
// A read may omit the secret entirely.
type EndpointResult struct {
	confidential
	Endpoint WebhookEndpoint `json:"endpoint"`
}

// Deletion records the endpoint affected by an unsubscribe operation.
//
// Inspect the deletion flag before retiring the receiver's local configuration.
type Deletion struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}
