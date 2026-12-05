// Package api defines the common response and request types for Exchanger services.
package api

import (
	"encoding/json"
	"time"
)

// Response contains a successful operation's typed result, localized message and metadata.
type Response[T any] struct {
	Result T
	// RawResult retains the original result for optional or future fields.
	// Secret-bearing webhook create and rotation receipts omit it; use the
	// explicit endpoint secret accessor to persist those one-time values.
	RawResult json.RawMessage
	Message   string
	Metadata  Metadata
}

// Metadata contains tracing and continuation data from the API envelope and
// response headers. Headers are retained even on a non-API response.
type Metadata struct {
	RequestID           string          `json:"request_id"`
	CorrelationID       string          `json:"correlation_id"`
	Timestamp           time.Time       `json:"timestamp"`
	Pagination          *Pagination     `json:"pagination,omitempty"`
	Filters             json.RawMessage `json:"filters,omitempty"`
	Sort                []string        `json:"sort,omitempty"`
	Summary             json.RawMessage `json:"summary,omitempty"`
	HTTPStatus          int             `json:"-"`
	RetryAfter          string          `json:"-"`
	IdempotencyReplayed bool            `json:"-"`
	RateLimit           *RateLimit      `json:"-"`
	Quota               *Quota          `json:"-"`
}

// Pagination describes a page or cursor-based list. Mode identifies which
// continuation fields are meaningful. Optional counts and cursors may be nil.
type Pagination struct {
	Mode        string   `json:"mode"`
	PerPage     int      `json:"per_page"`
	HasMore     bool     `json:"has_more"`
	CurrentPage *int64   `json:"current_page,omitempty"`
	LastPage    *int64   `json:"last_page,omitempty"`
	Total       *int64   `json:"total,omitempty"`
	From        *int64   `json:"from,omitempty"`
	To          *int64   `json:"to,omitempty"`
	Cursor      *string  `json:"cursor,omitempty"`
	NextCursor  *string  `json:"next_cursor,omitempty"`
	Sort        []string `json:"sort,omitempty"`
}

// RateLimit contains the request rate headers. ResetAfterSeconds is the
// number of seconds until the current gateway window expires.
type RateLimit struct {
	Limit             *int64
	Remaining         *int64
	ResetAfterSeconds *int64
}

// Quota describes the requested integration's current quota periods. Limit
// and Remaining retain the header values because either can be "unlimited".
type Quota struct {
	Period         string
	Limit          string
	Used           *int64
	Remaining      string
	ResetAt        string
	MonthLimit     string
	MonthRemaining string
	MonthResetAt   string
}
