package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrMissingCredentials is returned before a private request can be sent without credentials.
var ErrMissingCredentials = errors.New("exchanger: private operations require a bearer token and HMAC secret")

// APIError reports a rejected operation with a stable API code. Message is the
// server's localized explanation and Details holds its optional JSON context.
type APIError struct {
	Code     string
	Message  string
	Details  json.RawMessage
	Metadata Metadata
}

// Error returns a bounded, single-line diagnostic with the API code and HTTP
// status. Code and Message remain unchanged for application error handling.
func (e *APIError) Error() string {
	return fmt.Sprintf("exchanger: API error %s (HTTP %d)", safeDiagnosticCode(e.Code), e.Metadata.HTTPStatus)
}

const maxDiagnosticCodeRunes = 128

// safeDiagnosticCode escapes control characters and limits work on a server
// supplied code before it can be interpolated into a line-oriented log.
func safeDiagnosticCode(code string) string {
	var prefix strings.Builder
	runes := 0
	truncated := false
	for _, current := range code {
		if runes == maxDiagnosticCodeRunes {
			truncated = true
			break
		}
		prefix.WriteRune(current)
		runes++
	}

	quoted := strconv.Quote(prefix.String())
	printable := quoted[1 : len(quoted)-1]
	if truncated {
		printable += "..."
	}
	return printable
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
