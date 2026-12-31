package webhook

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
)

// Event contains an authenticated notification and the attempt that delivered
// it. ID remains stable across retries, while SignedAt describes one attempt.
type Event struct {
	ID             string     `json:"id"`
	Type           string     `json:"type"`
	CreatedAt      *time.Time `json:"created_at"`
	RequestID      string     `json:"request_id"`
	CorrelationID  string     `json:"correlation_id"`
	PayloadVersion string     `json:"payload_version"`
	Test           bool       `json:"test,omitempty"`
	SampleOf       string     `json:"sample_of,omitempty"`
	Data           Data       `json:"data"`
	Attempt        int        `json:"-"`
	SignedAt       time.Time  `json:"-"`
}

// Data contains a pointer to the affected resource and optional status codes.
// Fetch the resource through the API if the application needs its full state.
type Data struct {
	Resource   Resource `json:"resource"`
	FromStatus *int64   `json:"from_status,omitempty"`
	ToStatus   *int64   `json:"to_status,omitempty"`
}

// Resource identifies the subject of a compact notification. Test and
// installation events can explicitly carry null identifiers or types.
type Resource struct {
	Type *string `json:"type"`
	ID   *string `json:"id"`
}

// decodeEvent applies the compact projection after authentication. Field names
// are matched exactly so that case-insensitive aliases cannot override IDs.
func decodeEvent(body []byte) (Event, bool) {
	if !jsoncheck.Object(body, 128, 8) {
		return Event{}, false
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(body, &object) != nil {
		return Event{}, false
	}
	var event Event
	for key, raw := range object {
		var target any
		switch key {
		case "id":
			target = &event.ID
		case "type":
			target = &event.Type
		case "created_at":
			var text string
			if json.Unmarshal(raw, &text) != nil {
				return Event{}, false
			}
			createdAt, valid := jsoncheck.Timestamp(text)
			if !valid {
				return Event{}, false
			}
			event.CreatedAt = &createdAt
			continue
		case "request_id":
			target = &event.RequestID
		case "correlation_id":
			target = &event.CorrelationID
		case "test":
			if !bytes.Equal(raw, []byte("true")) {
				return Event{}, false
			}
			event.Test = true
			continue
		case "sample_of":
			target = &event.SampleOf
		case "payload_version":
			target = &event.PayloadVersion
		default:
			// Only the outer envelope permits extensions. Validate the closed
			// data object separately once the payload version is known.
			continue
		}
		if bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, target) != nil {
			return Event{}, false
		}
	}
	if event.PayloadVersion != "v2" || event.CreatedAt == nil || object["request_id"] == nil || object["correlation_id"] == nil {
		return Event{}, false
	}
	var data map[string]json.RawMessage
	var fields map[string]json.RawMessage
	if json.Unmarshal(object["data"], &data) != nil || json.Unmarshal(data["resource"], &fields) != nil ||
		len(fields) != 2 || fields["type"] == nil || fields["id"] == nil ||
		json.Unmarshal(data["resource"], &event.Data.Resource) != nil {
		return Event{}, false
	}
	for key, raw := range data {
		switch key {
		case "resource":
			continue
		case "from_status", "to_status":
			status, valid := statusCode(raw)
			if !valid {
				return Event{}, false
			}
			if key == "from_status" {
				event.Data.FromStatus = &status
			} else {
				event.Data.ToStatus = &status
			}
		default:
			return Event{}, false
		}
	}
	return event, true
}

// statusCode receives a syntactically valid JSON value and returns an
// integer only if it is exact and within the interoperable signed range.
// Decimal shifts are bounded before allocating any zeroes. Parsing directly
// from the token avoids rounding a fractional status to an accepted integer.
func statusCode(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 || (raw[0] != '-' && (raw[0] < '0' || raw[0] > '9')) {
		return 0, false
	}
	text, negative := strings.CutPrefix(string(raw), "-")
	mantissa, exponentText, hasExponent := strings.Cut(strings.ToLower(text), "e")
	integer, fraction, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(integer+fraction, "0")
	if digits == "" {
		return 0, true
	}
	exponent := 0
	if hasExponent {
		value, err := strconv.ParseInt(exponentText, 10, 32)
		if err != nil || value < -int64(len(digits)) || value > int64(len(fraction))+16 {
			return 0, false
		}
		exponent = int(value)
	}
	shift := exponent - len(fraction)
	if shift < 0 {
		end := len(digits) + shift
		if end <= 0 || strings.Trim(digits[end:], "0") != "" {
			return 0, false
		}
		digits = digits[:end]
	} else if len(digits)+shift <= 16 {
		digits += strings.Repeat("0", shift)
	} else {
		return 0, false
	}
	value, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || value > 1<<53-1 {
		return 0, false
	}
	if negative {
		value = -value
	}
	return value, true
}
