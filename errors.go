package exchanger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
)

// ValidationError indicates that an argument, configuration or local
// request failed validation before any HTTP attempt was made.
type ValidationError struct {
	Reason string
}

// Error returns a local explanation that never embeds the rejected input
// or any credential supplied when constructing the client.
func (e ValidationError) Error() string {
	return "exchanger: " + e.Reason
}

// validationError constructs a caller-correctable failure. Only pass static
// explanations or field names known to the SDK.
func validationError(message string) error {
	return &ValidationError{Reason: message}
}

// TransportError marks a failed HTTP exchange. A write may have reached
// the server even when no reply arrived. Inspect cancellation with errors.Is.
type TransportError struct {
	Meta  Metadata `json:"-"`
	cause error
}

// Error omits the transport's text, which may include the complete URL
// and private query parameters, while distinguishing caller cancellation.
func (e TransportError) Error() string {
	switch {
	case errors.Is(e.cause, context.Canceled):
		return "exchanger: request cancelled"
	case errors.Is(e.cause, context.DeadlineExceeded):
		return "exchanger: request deadline exceeded"
	default:
		return "exchanger: HTTP exchange failed"
	}
}

// Format prevents reflection from rendering the original transport error
// or response headers alongside the safe explanation.
func (e TransportError) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, e.Error())
}

// Unwrap allows callers to inspect transport causes, including certificate
// and context errors. Treat underlying custom errors as private diagnostics.
func (e TransportError) Unwrap() error {
	return e.cause
}

// transportFailure strips URL-bearing wrappers before exposing the cause.
// A cancelled request context takes priority over a resulting socket error.
func transportFailure(ctx context.Context, meta Metadata, cause error) error {
	if ctx.Err() != nil {
		cause = ctx.Err()
	}
	for {
		wrapper, ok := cause.(*url.Error)
		if !ok {
			break
		}
		cause = wrapper.Err
	}
	return &TransportError{Meta: meta, cause: cause}
}

// ProtocolError describes a received response that cannot be interpreted
// as the promised operation result. Meta includes any available trace IDs.
type ProtocolError struct {
	Meta   Metadata `json:"-"`
	Reason string
}

// Error uses only the local decoding explanation and numeric status.
// The server's body is never interpolated into this diagnostic.
func (e ProtocolError) Error() string {
	return fmt.Sprintf("exchanger: %s (HTTP %d)", e.Reason, e.Meta.HTTPStatus)
}

// Format prevents verbose formatting verbs from printing response metadata
// or a request filter preserved there.
func (e ProtocolError) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, e.Error())
}

// decodingError records the furthest validated metadata for malformed
// envelopes, missing required fields and invalid operation results.
func decodingError(meta Metadata, message string) error {
	return &ProtocolError{Meta: meta, Reason: message}
}

// APIError preserves the machine-readable code, localized message and original
// failure document. Details contains a JSON object or the literal null.
// All these fields are untrusted and
// may contain personal data. Inspect them explicitly instead of logging them.
type APIError struct {
	Meta    Metadata        `json:"-"`
	Code    string          `json:"-"`
	Message string          `json:"-"`
	Details json.RawMessage `json:"-"`
	Raw     json.RawMessage `json:"-"`
}

// Error reports the actual response status without allowing unknown server
// codes or text to become part of ordinary diagnostic output.
func (e APIError) Error() string {
	return fmt.Sprintf("exchanger: API request failed (HTTP %d)", e.Meta.HTTPStatus)
}

// Format preserves the same redaction for values, pointers and verbose
// formatting verbs, including when an API error is nested in another value.
func (e APIError) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, e.Error())
}
