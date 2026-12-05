package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxSafeInteger = 9_007_199_254_740_991

var (
	uuidPattern     = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	typePattern     = regexp.MustCompile(`^[!-~]+$`)
	numberPattern   = regexp.MustCompile(`^[1-9][0-9]{0,15}$`)
	signatureFormat = regexp.MustCompile(`^sha256=[0-9a-f]{64}$`)
	dateTimeFormat  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}[Tt]([01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](\.[0-9]+)?([Zz]|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

	// ErrInvalidNotification reports an untrusted or malformed v2 notification.
	ErrInvalidNotification = errors.New("exchanger: invalid webhook notification")
)

// Notification is the authenticated payload from an incoming v2 delivery.
// Persist its ID to handle additional deliveries of the same event idempotently.
type Notification struct {
	ID             string           `json:"id"`
	Type           string           `json:"type"`
	CreatedAt      string           `json:"created_at"`
	RequestID      string           `json:"request_id"`
	CorrelationID  string           `json:"correlation_id"`
	PayloadVersion string           `json:"payload_version"`
	Data           NotificationData `json:"data"`
	Test           bool             `json:"test,omitempty"`
	SampleOf       *string          `json:"sample_of,omitempty"`
}

// NotificationData contains the resource reference and optional status transition.
type NotificationData struct {
	Resource   ResourceReference `json:"resource"`
	FromStatus *int64            `json:"from_status,omitempty"`
	ToStatus   *int64            `json:"to_status,omitempty"`
}

// ResourceReference identifies the resource retrievable through the authenticated API.
type ResourceReference struct {
	Type *string `json:"type"`
	ID   *string `json:"id"`
}

// Verifier authenticates webhook deliveries independently of REST credentials.
// A verifier can be shared safely across concurrent handlers.
type Verifier struct {
	secret           string
	toleranceSeconds int64
}

// NewVerifier configures an endpoint's signing secret and an optional delivery
// timestamp tolerance in whole seconds. The default is 300 seconds.
func NewVerifier(secret string, tolerance ...time.Duration) (*Verifier, error) {
	if secret == "" || len(tolerance) > 1 {
		return nil, errors.New("exchanger: a webhook secret and at most one tolerance are required")
	}
	window := int64(300)
	if len(tolerance) == 1 {
		if tolerance[0] < 0 || tolerance[0]%time.Second != 0 {
			return nil, errors.New("exchanger: webhook tolerance must be non-negative whole seconds")
		}
		window = int64(tolerance[0] / time.Second)
	}

	return &Verifier{secret: secret, toleranceSeconds: window}, nil
}

// String formats the verifier without exposing its endpoint secret.
func (v Verifier) String() string {
	return "exchanger webhook verifier"
}

// GoString redacts the endpoint secret when the verifier is formatted with %#v.
func (v Verifier) GoString() string {
	return v.String()
}

// Verify checks the incoming headers and exact HTTP body. The timestamp window
// applies to each delivery attempt, independently of the event creation time.
func (v *Verifier) Verify(headers http.Header, rawBody []byte) (Notification, error) {
	return v.VerifyAt(headers, rawBody, time.Now())
}

// VerifyAt verifies a delivery with the caller's clock. A rejected delivery
// always returns ErrInvalidNotification without embedding untrusted data.
func (v *Verifier) VerifyAt(headers http.Header, rawBody []byte, now time.Time) (Notification, error) {
	signed, ok := collectSignedHeaders(headers)
	nowSeconds := now.Unix()
	if !ok || v.secret == "" || nowSeconds < 0 || nowSeconds > maxSafeInteger ||
		signed.timestampValue < nowSeconds-v.toleranceSeconds ||
		signed.timestampValue > nowSeconds+v.toleranceSeconds {
		return Notification{}, ErrInvalidNotification
	}

	digest := sha256.Sum256(rawBody)
	text := strings.Join([]string{
		"webhook-v2", signed.id, signed.eventType, signed.timestamp,
		signed.attempt, signed.nonce, hex.EncodeToString(digest[:]),
	}, "\n")
	mac := hmac.New(sha256.New, []byte(v.secret))
	mac.Write([]byte(text))
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signed.signature)) || !utf8.Valid(rawBody) {
		return Notification{}, ErrInvalidNotification
	}

	result, ok := decodeNotification(rawBody, signed.id, signed.eventType)
	if !ok {
		return Notification{}, ErrInvalidNotification
	}

	return result, nil
}

// signedHeaders contains exactly one normalized value for each required header.
type signedHeaders struct {
	id             string
	eventType      string
	timestamp      string
	timestampValue int64
	attempt        string
	nonce          string
	signature      string
}

// collectSignedHeaders rejects repeated or ambiguous case-insensitive headers.
func collectSignedHeaders(headers http.Header) (signedHeaders, bool) {
	values := map[string]string{
		"x-webhook-event-id": "", "x-webhook-event-type": "", "x-webhook-timestamp": "",
		"x-webhook-attempt": "", "x-webhook-nonce": "", "x-webhook-signature-version": "",
		"x-webhook-signature": "",
	}
	for name, candidates := range headers {
		name = strings.ToLower(name)
		if previous, required := values[name]; required {
			if previous != "" || len(candidates) != 1 {
				return signedHeaders{}, false
			}
			value := strings.Trim(candidates[0], " \t")
			if value == "" {
				return signedHeaders{}, false
			}
			values[name] = value
		}
	}
	signed := signedHeaders{
		id: values["x-webhook-event-id"], eventType: values["x-webhook-event-type"],
		timestamp: values["x-webhook-timestamp"], attempt: values["x-webhook-attempt"],
		nonce: values["x-webhook-nonce"], signature: values["x-webhook-signature"],
	}
	timestamp, timestampOK := positiveNumber(signed.timestamp)
	_, attemptOK := positiveNumber(signed.attempt)
	if values["x-webhook-signature-version"] != "v2" || !uuidPattern.MatchString(signed.id) ||
		!uuidPattern.MatchString(signed.nonce) || !typePattern.MatchString(signed.eventType) ||
		strings.Contains(signed.eventType, ",") || !timestampOK || !attemptOK ||
		!signatureFormat.MatchString(signed.signature) {
		return signedHeaders{}, false
	}
	signed.timestampValue = timestamp
	return signed, true
}

// positiveNumber parses a positive canonical decimal within the interoperable integer range.
func positiveNumber(text string) (int64, bool) {
	if !numberPattern.MatchString(text) {
		return 0, false
	}
	number, err := strconv.ParseInt(text, 10, 64)
	return number, err == nil && number <= maxSafeInteger
}

// decodeNotification checks the envelope and binds its identity to the signed headers.
func decodeNotification(body []byte, id string, eventType string) (Notification, bool) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return Notification{}, false
	}

	var result Notification
	var ok bool
	if result.ID, ok = stringField(fields["id"]); !ok || result.ID != id {
		return Notification{}, false
	}
	if result.Type, ok = stringField(fields["type"]); !ok || result.Type != eventType {
		return Notification{}, false
	}
	if result.CreatedAt, ok = stringField(fields["created_at"]); !ok || !validEventTime(result.CreatedAt) {
		return Notification{}, false
	}
	if result.RequestID, ok = stringField(fields["request_id"]); !ok {
		return Notification{}, false
	}
	if result.CorrelationID, ok = stringField(fields["correlation_id"]); !ok {
		return Notification{}, false
	}
	if result.PayloadVersion, ok = stringField(fields["payload_version"]); !ok || result.PayloadVersion != "v2" {
		return Notification{}, false
	}
	if result.Data, ok = compactData(fields["data"]); !ok {
		return Notification{}, false
	}
	if test, present := fields["test"]; present {
		if string(test) != "true" {
			return Notification{}, false
		}
		result.Test = true
	}
	if sample, present := fields["sample_of"]; present {
		value, valid := stringField(sample)
		if !valid {
			return Notification{}, false
		}
		result.SampleOf = &value
	}
	return result, true
}

// validEventTime checks the calendar and RFC 3339 time zone syntax accepted by v2.
func validEventTime(value string) bool {
	if !dateTimeFormat.MatchString(value) || strings.HasPrefix(value, "0000-") {
		return false
	}
	_, err := time.Parse(time.RFC3339Nano, strings.ToUpper(value))
	return err == nil
}

// stringField validates a JSON string without treating null as an empty string.
func stringField(raw json.RawMessage) (string, bool) {
	var value *string
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return "", false
	}
	return *value, true
}

// compactData validates the closed resource reference and its optional status fields.
func compactData(raw json.RawMessage) (NotificationData, bool) {
	var data map[string]json.RawMessage
	if err := json.Unmarshal(raw, &data); err != nil || data == nil {
		return NotificationData{}, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data["resource"], &fields); err != nil || len(fields) != 2 ||
		fields["type"] == nil || fields["id"] == nil {
		return NotificationData{}, false
	}
	var result NotificationData
	if err := json.Unmarshal(fields["type"], &result.Resource.Type); err != nil {
		return NotificationData{}, false
	}
	if err := json.Unmarshal(fields["id"], &result.Resource.ID); err != nil {
		return NotificationData{}, false
	}
	for field, rawValue := range data {
		switch field {
		case "resource":
			continue
		case "from_status":
			result.FromStatus = statusNumber(rawValue)
			if result.FromStatus == nil {
				return NotificationData{}, false
			}
		case "to_status":
			result.ToStatus = statusNumber(rawValue)
			if result.ToStatus == nil {
				return NotificationData{}, false
			}
		default:
			return NotificationData{}, false
		}
	}
	return result, true
}

// statusNumber accepts JSON integers, including integral decimal notation, in the safe range.
func statusNumber(raw json.RawMessage) *int64 {
	if len(raw) == 0 || (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) {
		return nil
	}
	value, err := strconv.ParseFloat(string(raw), 64)
	if err != nil || math.Abs(value) > maxSafeInteger || math.Trunc(value) != value {
		return nil
	}
	result := int64(value)
	return &result
}
