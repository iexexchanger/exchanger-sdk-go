package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
)

// ErrMissingCredentials is returned before a private request can be sent without credentials.
var ErrMissingCredentials = errors.New("exchanger: private operations require a bearer token and HMAC secret")

// APIError reports a rejected operation with a stable API code. Code, Message,
// Details, and Metadata retain the server's original values for explicit
// application handling. Routine formatting and JSON diagnostics omit them
// because a server can echo credentials or customer data in those fields.
type APIError struct {
	Code     string
	Message  string
	Details  json.RawMessage
	Metadata Metadata
}

// Error returns a fixed diagnostic and the numeric HTTP status without any
// server-supplied text. Inspect Code and Message explicitly when needed.
func (e APIError) Error() string {
	return fmt.Sprintf("exchanger: API request failed (HTTP %d)", e.Metadata.HTTPStatus)
}

// Format prevents delegated fmt verbs from reflecting over raw server fields.
func (e APIError) Format(state fmt.State, verb rune) {
	diagnostic := e.Error()
	if verb == 'q' {
		diagnostic = strconv.Quote(diagnostic)
	}
	_, _ = io.WriteString(state, diagnostic)
}

// LogValue provides a fixed value for structured logs that receive the error
// as an attribute rather than calling Error directly.
func (e APIError) LogValue() slog.Value {
	return slog.StringValue(e.Error())
}

// MarshalJSON serializes a diagnostic receipt without server-provided text or
// metadata payloads. Use the exported fields explicitly for application logic.
func (e APIError) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		HTTPStatus int    `json:"http_status"`
		Code       string `json:"code"`
		Message    string `json:"message"`
		Details    string `json:"details"`
	}{
		HTTPStatus: e.Metadata.HTTPStatus,
		Code:       "[redacted]",
		Message:    "[redacted]",
		Details:    "[redacted]",
	})
}

// ProtocolError reports an HTTP response that does not match the API contract.
// Metadata can contain tracing identifiers and Retry-After from proxy headers.
type ProtocolError struct {
	Reason   string
	Metadata Metadata
}

// Error returns a short explanation without including the response body.
func (e *ProtocolError) Error() string {
	return fmt.Sprintf("exchanger: %s (HTTP %d)", e.Reason, e.Metadata.HTTPStatus)
}

// TransportError reports a network or response reading failure. Its underlying
// error is available through errors.Is and errors.As. The request URL is removed
// from net/http's error wrappers before exposure because queries can contain
// personal or payment data.
type TransportError struct {
	Err      error
	Metadata Metadata
}

// Error returns a diagnostic without including the client's request or credentials.
func (e *TransportError) Error() string {
	return "exchanger: HTTP transport failed"
}

// Unwrap exposes the underlying transport error, including context cancellation.
func (e *TransportError) Unwrap() error {
	return e.Err
}

// ErrIdempotencyKeyRequired is returned when a write requires a caller-owned key.
var ErrIdempotencyKeyRequired = errors.New("exchanger: this operation requires an idempotency key")

// ErrInvalidIdempotencyKey reports an unsupported key format or an attempt to
// attach an idempotency key to an operation without signed write semantics.
var ErrInvalidIdempotencyKey = errors.New("exchanger: invalid idempotency key")

// RequestError reports invalid local input before any HTTP request is sent.
type RequestError struct {
	Reason string
}

// Error returns an explanation without including the input values.
func (e *RequestError) Error() string {
	return "exchanger: " + e.Reason
}
