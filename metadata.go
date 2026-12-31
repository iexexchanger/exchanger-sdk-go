package exchanger

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
)

// Metadata joins HTTP diagnostics and API envelope data. RetryAfter retains
// the server's exact header, whether a delay or an HTTP date. Filters and
// Summary preserve endpoint-specific JSON without floating-point conversion.
type Metadata struct {
	nonBody
	HTTPStatus          int
	RequestID           string
	CorrelationID       string
	Timestamp           time.Time
	Message             string
	RetryAfter          string
	IdempotencyReplayed bool
	RateLimit           *RateLimit
	Quota               *Quota
	Pagination          *Pagination
	Filters             json.RawMessage
	Summary             json.RawMessage
	Sort                []string
}

// RateLimit contains the gateway's current request allowance. A nil field
// denotes an absent or malformed header. Reset is a delay in seconds.
type RateLimit struct {
	Limit     *int
	Remaining *int
	Reset     *int
}

// Quota preserves the API's period and monthly headers as strings. Limits
// and remainders may contain the literal "unlimited" in place of a number.
type Quota struct {
	Period         string
	Limit          string
	Used           string
	Remaining      string
	Reset          string
	MonthLimit     string
	MonthRemaining string
	MonthReset     string
}

// Pagination describes either a numbered page or an opaque cursor window.
// Preserve cursor strings exactly, including punctuation. Numeric bounds may
// be absent for cursor responses and empty pages.
type Pagination struct {
	Mode        string   `json:"mode"`
	PerPage     int      `json:"per_page"`
	HasMore     bool     `json:"has_more"`
	CurrentPage *int     `json:"current_page"`
	LastPage    *int     `json:"last_page"`
	Total       *int     `json:"total"`
	From        *int     `json:"from"`
	To          *int     `json:"to"`
	Cursor      *string  `json:"cursor"`
	NextCursor  *string  `json:"next_cursor"`
	Sort        []string `json:"sort"`
}

// headerMetadata extracts trace information even on redirects, truncated
// responses and proxy failures that do not contain an API envelope. An
// ambiguous replay marker is a protocol failure, even on HTTP success.
func headerMetadata(reply *http.Response) (Metadata, error) {
	h := reply.Header
	meta := Metadata{
		HTTPStatus:    reply.StatusCode,
		RequestID:     h.Get("X-Request-Id"),
		CorrelationID: h.Get("X-Correlation-Id"),
		RetryAfter:    h.Get("Retry-After"),
	}
	limits := RateLimit{
		Limit:     nonnegativeHeader(h.Get("X-RateLimit-Limit")),
		Remaining: nonnegativeHeader(h.Get("X-RateLimit-Remaining")),
		Reset:     nonnegativeHeader(h.Get("X-RateLimit-Reset")),
	}
	if limits != (RateLimit{}) {
		meta.RateLimit = &limits
	}
	quota := Quota{
		Period:         h.Get("X-Api-Quota-Period"),
		Limit:          h.Get("X-Api-Quota-Limit"),
		Used:           h.Get("X-Api-Quota-Used"),
		Remaining:      h.Get("X-Api-Quota-Remaining"),
		Reset:          h.Get("X-Api-Quota-Reset"),
		MonthLimit:     h.Get("X-Api-Quota-Month-Limit"),
		MonthRemaining: h.Get("X-Api-Quota-Month-Remaining"),
		MonthReset:     h.Get("X-Api-Quota-Month-Reset"),
	}
	if quota != (Quota{}) {
		meta.Quota = &quota
	}
	replay := h.Values("Idempotency-Replayed")
	if len(replay) != 0 {
		if len(replay) != 1 || (!strings.EqualFold(replay[0], "true") && !strings.EqualFold(replay[0], "false")) {
			return meta, decodingError(meta, "invalid idempotency replay header")
		}
		meta.IdempotencyReplayed = strings.EqualFold(replay[0], "true")
	}
	return meta, nil
}

// nonnegativeHeader distinguishes an exhausted rate limit from an
// unreported one without making optional telemetry fatal to an operation.
func nonnegativeHeader(text string) *int {
	value, err := strconv.Atoi(text)
	if err != nil || value < 0 {
		return nil
	}
	return &value
}

// readMeta validates the required trace fields before replacing header
// fallbacks. Optional pagination must explicitly report continuation state.
func (meta *Metadata) readMeta(document json.RawMessage) error {
	var fields struct {
		RequestID     string          `json:"request_id"`
		CorrelationID string          `json:"correlation_id"`
		Timestamp     string          `json:"timestamp"`
		Pagination    json.RawMessage `json:"pagination"`
		Filters       json.RawMessage `json:"filters"`
		Summary       json.RawMessage `json:"summary"`
		Sort          []string        `json:"sort"`
	}
	if json.Unmarshal(document, &fields) != nil || fields.RequestID == "" || fields.CorrelationID == "" {
		return decodingError(*meta, "invalid response metadata")
	}
	timestamp, valid := jsoncheck.Timestamp(fields.Timestamp)
	if !valid || timestamp.IsZero() {
		return decodingError(*meta, "invalid response timestamp")
	}
	meta.RequestID = fields.RequestID
	meta.CorrelationID = fields.CorrelationID
	meta.Timestamp = timestamp
	meta.Filters = fields.Filters
	meta.Summary = fields.Summary
	meta.Sort = fields.Sort
	if fields.Pagination == nil {
		return nil
	}
	var page Pagination
	var present map[string]json.RawMessage
	if json.Unmarshal(fields.Pagination, &page) != nil || json.Unmarshal(fields.Pagination, &present) != nil ||
		page.PerPage <= 0 || (string(present["has_more"]) != "true" && string(present["has_more"]) != "false") {
		return decodingError(*meta, "invalid pagination metadata")
	}
	switch page.Mode {
	case "page":
		if page.CurrentPage == nil || *page.CurrentPage < 1 || page.LastPage == nil || *page.LastPage < 1 ||
			page.Total == nil || *page.Total < 0 {
			return decodingError(*meta, "invalid numbered page")
		}
	case "cursor":
		if len(page.Sort) != 1 || (page.Sort[0] != "id" && page.Sort[0] != "-id") ||
			(meta.Sort != nil && !slices.Equal(meta.Sort, page.Sort)) {
			return decodingError(*meta, "invalid cursor sort")
		}
		if present["cursor"] == nil || present["next_cursor"] == nil || page.HasMore != (page.NextCursor != nil) ||
			(page.Cursor != nil && *page.Cursor == "") || (page.NextCursor != nil && *page.NextCursor == "") {
			return decodingError(*meta, "invalid cursor page")
		}
	default:
		return decodingError(*meta, "unknown pagination mode")
	}
	meta.Pagination = &page
	return nil
}
