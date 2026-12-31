package exchanger

import (
	"encoding/json"
)

// WebhookEventPayload identifies the version of the recorded event body.
//
// Choose the corresponding receiver contract when inspecting archived events.
type WebhookEventPayload struct {
	PayloadVersion string `json:"payload_version"`
}

// WebhookDeliveryResponse captures the HTTP status and latency reported for a
// callback.
//
// Receiver response bodies may be withheld, so use the status to guide diagnosis.
type WebhookDeliveryResponse struct {
	Status     *int64          `json:"status"`
	Body       json.RawMessage `json:"body"`
	DurationMS *int64          `json:"duration_ms"`
}

// WebhookDeliveryAttempt records the duration and outcome of one HTTP attempt.
//
// Group attempts by their parent delivery when diagnosing repeated notifications.
type WebhookDeliveryAttempt struct {
	Attempt        int64   `json:"attempt"`
	Status         string  `json:"status"`
	ResponseStatus *int64  `json:"response_status"`
	ErrorCode      *string `json:"error_code"`
	DurationMS     *int64  `json:"duration_ms"`
	StartedAt      string  `json:"started_at"`
	FinishedAt     *string `json:"finished_at"`
	NextRetryAt    *string `json:"next_retry_at"`
}

// WebhookDelivery tracks attempts to deliver one event to a subscribed endpoint.
//
// Check the latest response, scheduled retry and any blocking reason before
// retrying manually.
type WebhookDelivery struct {
	confidential
	PayloadVersion     *string                  `json:"payload_version"`
	SignatureVersion   *string                  `json:"signature_version"`
	RetryBlockedReason *string                  `json:"retry_blocked_reason"`
	ID                 string                   `json:"id"`
	Status             string                   `json:"status"`
	Attempt            int64                    `json:"attempt"`
	Endpoint           json.RawMessage          `json:"endpoint"`
	Event              json.RawMessage          `json:"event"`
	Request            json.RawMessage          `json:"request"`
	Response           *WebhookDeliveryResponse `json:"response"`
	Attempts           []WebhookDeliveryAttempt `json:"attempts"`
	Error              json.RawMessage          `json:"error"`
	NextRetryAt        *string                  `json:"next_retry_at"`
	DeliveredAt        *string                  `json:"delivered_at"`
}

// WebhookEvent represents an event in the installation's outbound history.
//
// Several endpoint deliveries can share this ID, each with an independent attempt
// history.
type WebhookEvent struct {
	confidential
	ID              string              `json:"id"`
	Type            string              `json:"type"`
	Resource        json.RawMessage     `json:"resource"`
	Status          string              `json:"status"`
	RequestID       *string             `json:"request_id"`
	CorrelationID   *string             `json:"correlation_id"`
	IdempotencyKey  *string             `json:"idempotency_key"`
	Payload         WebhookEventPayload `json:"payload"`
	DeliveriesCount int64               `json:"deliveries_count"`
	Deliveries      []WebhookDelivery   `json:"deliveries"`
	CreatedAt       *string             `json:"created_at"`
}

// EventList contains the events visible on one page of outbound history.
//
// Follow the response cursor to inspect earlier events.
type EventList struct {
	Events []WebhookEvent `json:"events"`
}

// EventRecord returns a single event by its public identifier.
//
// Use the linked delivery records to investigate callback failures.
type EventRecord struct {
	Event WebhookEvent `json:"event"`
}

// DeliveryList contains a page of delivery records.
//
// The response metadata holds the cursor for continuing the same filtered search.
type DeliveryList struct {
	Deliveries []WebhookDelivery `json:"deliveries"`
}

// DeliveryRecord returns the complete delivery record after a lookup or retry
// request.
//
// Check the latest attempt separately from the event's creation time.
type DeliveryRecord struct {
	Delivery WebhookDelivery `json:"delivery"`
}
