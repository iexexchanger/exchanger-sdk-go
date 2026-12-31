// Package webhook authenticates compact v2 deliveries without an API client.
// Save event IDs atomically with application effects to handle repeat delivery.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultBodyLimit bounds unauthenticated data before its digest is computed.
// Apply the same cap when reading the HTTP request into memory.
const DefaultBodyLimit = 1 << 20

// ErrInvalidDelivery deliberately covers malformed input, stale deliveries,
// authentication failures and invalid payloads with the same public error.
var ErrInvalidDelivery = errors.New("webhook: invalid delivery")

// Verifier uses a single endpoint's signing secret and is safe to share
// between handlers. It does not retain delivery bodies or event IDs.
type Verifier struct {
	secret    []byte
	bodyLimit int
}

// Option carries a setting for New. Its fields are private so that applying
// an option cannot mutate a verifier shared by several active handlers.
type Option struct {
	bodyLimit int
}

// WithBodyLimit sets a positive maximum number of signed body bytes.
// New rejects an invalid limit when constructing the verifier.
func WithBodyLimit(maxBytes int) Option {
	return Option{bodyLimit: maxBytes}
}

// New binds one webhook endpoint secret exactly as issued. The returned
// verifier accepts at most DefaultBodyLimit bytes unless configured otherwise.
// An empty secret, a zero option or a nonpositive body limit returns an error.
func New(secret string, options ...Option) (*Verifier, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("webhook: endpoint secret is required")
	}
	v := &Verifier{secret: []byte(secret), bodyLimit: DefaultBodyLimit}
	for _, option := range options {
		if option.bodyLimit < 1 {
			return nil, errors.New("webhook: body limit must be positive")
		}
		v.bodyLimit = option.bodyLimit
	}
	return v, nil
}

// Format suppresses the endpoint secret even when a caller requests a
// detailed Go representation or uses an unsupported formatting verb.
func (Verifier) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "webhook.Verifier{[redacted]}")
}

// Verify authenticates the unmodified HTTP body and signed headers at the
// current time. It returns ErrInvalidDelivery when verification fails. On
// success, deduplicate by Event.ID before applying the event to local state.
func (v *Verifier) Verify(headers http.Header, body []byte) (Event, error) {
	return v.VerifyAt(headers, body, time.Now())
}

// VerifyAt uses a trusted receiver clock and permits five minutes of skew
// in either direction. Never supply the sender's header as now. A malformed,
// stale or unauthenticated delivery returns ErrInvalidDelivery and no event.
// The body is decoded only after the signature has been authenticated.
func (v *Verifier) VerifyAt(headers http.Header, body []byte, now time.Time) (Event, error) {
	if v == nil || len(v.secret) == 0 || len(body) == 0 || len(body) > v.bodyLimit {
		return Event{}, ErrInvalidDelivery
	}
	signed, ok := readHeaders(headers)
	if !ok {
		return Event{}, ErrInvalidDelivery
	}
	attempt, err := strconv.ParseInt(signed.Get("X-Webhook-Attempt"), 10, 32)
	if err != nil || attempt < 1 || strconv.FormatInt(attempt, 10) != signed.Get("X-Webhook-Attempt") {
		return Event{}, ErrInvalidDelivery
	}
	timestamp := signed.Get("X-Webhook-Timestamp")
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || seconds <= 0 || strconv.FormatInt(seconds, 10) != timestamp || seconds < now.Unix()-300 || seconds > now.Unix()+300 {
		return Event{}, ErrInvalidDelivery
	}
	id := signed.Get("X-Webhook-Event-Id")
	eventType := signed.Get("X-Webhook-Event-Type")
	digest := sha256.Sum256(body)
	canonical := strings.Join([]string{
		"webhook-v2", id, eventType, timestamp, signed.Get("X-Webhook-Attempt"),
		signed.Get("X-Webhook-Nonce"), hex.EncodeToString(digest[:]),
	}, "\n")
	mac := hmac.New(sha256.New, v.secret)
	_, _ = io.WriteString(mac, canonical)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signed.Get("X-Webhook-Signature"))) {
		return Event{}, ErrInvalidDelivery
	}
	event, ok := decodeEvent(body)
	if !ok || event.ID != id || event.Type != eventType {
		return Event{}, ErrInvalidDelivery
	}
	event.Attempt = int(attempt)
	event.SignedAt = time.Unix(seconds, 0).UTC()
	return event, nil
}

var (
	uuid      = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
	eventName = regexp.MustCompile(`^[!-~]{1,191}$`)
)

// readHeaders extracts exactly one copy of every signed field. It rejects
// excessive header counts and byte lengths, including unrelated fields.
// Case variants must not let two middleware layers choose different values.
func readHeaders(headers http.Header) (http.Header, bool) {
	const maxFields = 128
	if len(headers) > maxFields {
		return nil, false
	}
	valuesLeft := maxFields
	bytesLeft := 64 << 10
	signed := make(http.Header, 7)
	for name, values := range headers {
		if len(name) > 256 || len(values) > valuesLeft {
			return nil, false
		}
		valuesLeft -= len(values)
		for _, value := range values {
			if len(value) > 8192 {
				return nil, false
			}
			bytesLeft -= len(name) + len(value) + 4
			if bytesLeft < 0 {
				return nil, false
			}
		}
		key := http.CanonicalHeaderKey(name)
		switch key {
		case "X-Webhook-Event-Id", "X-Webhook-Event-Type", "X-Webhook-Nonce", "X-Webhook-Attempt",
			"X-Webhook-Timestamp", "X-Webhook-Signature-Version", "X-Webhook-Signature":
			if _, seen := signed[key]; seen || len(values) != 1 || values[0] == "" {
				return nil, false
			}
			signed[key] = values
		}
	}
	if len(signed) != 7 || signed.Get("X-Webhook-Signature-Version") != "v2" ||
		!uuid.MatchString(signed.Get("X-Webhook-Event-Id")) || !uuid.MatchString(signed.Get("X-Webhook-Nonce")) ||
		!eventName.MatchString(signed.Get("X-Webhook-Event-Type")) ||
		strings.Contains(signed.Get("X-Webhook-Event-Type"), ",") {
		return nil, false
	}
	return signed, true
}
