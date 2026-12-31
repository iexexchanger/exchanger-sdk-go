package exchanger

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Options applies to one request. An empty Locale inherits the configured
// language. IdempotencyKey is reserved for writes without a dedicated key
// parameter. Do not send multiple sets of options to one call.
type Options struct {
	nonBody
	Locale         string
	CorrelationID  string
	IdempotencyKey string
}

// Result pairs a validated resource with the response metadata and the full
// envelope. Raw is withheld for subscription responses that carry a private
// receiver URL or a signing secret. Other results may contain personal data,
// so store them with the same protection as the original API response.
type Result[T any] struct {
	nonBody
	Data T
	Meta Metadata
	Raw  json.RawMessage
}

// confidential prevents ordinary formatting and structured logging from
// exposing a body. Explicit JSON encoding remains available for transmission.
type confidential struct{}

// String omits the model contents from messages produced by fmt and logging
// libraries that consult fmt.Stringer.
func (confidential) String() string {
	return "[redacted]"
}

// GoString applies the same policy to diagnostic dumps that request Go
// syntax, including values nested in container types.
func (confidential) GoString() string {
	return "[redacted]"
}

// Format covers additional verbs such as hexadecimal and quoted formats.
// No bytes from the containing value are passed to the writer.
func (confidential) Format(state fmt.State, verb rune) {
	_, _ = io.WriteString(state, "[redacted]")
}

// LogValue supplies a constant scalar to structured handlers before they can
// inspect the value or serialize its fields.
func (confidential) LogValue() slog.Value {
	return slog.StringValue("[redacted]")
}

// nonBody conceals request controls and response envelopes in generic JSON
// logs. These values never participate in the JSON body of an API call.
type nonBody struct {
	confidential
}

// MarshalJSON emits a constant string regardless of the enclosing fields.
// For response data use Result.Data or the explicit Result.Raw bytes.
func (nonBody) MarshalJSON() ([]byte, error) {
	return []byte(`"[redacted]"`), nil
}

// perform binds the per-call controls, invokes the shared session exactly
// once and checks the operation's wire contract before returning any data.
// Failed decodes expose only the response metadata, never partial resources.
func perform[T any](
	ctx context.Context,
	session *session,
	op operation.Definition,
	args arguments,
	check guard,
	options []Options,
) (*Result[T], error) {
	if len(options) > 1 {
		return nil, validationError("pass at most one set of options")
	}
	if len(options) == 1 {
		controls := options[0]
		args.Locale = controls.Locale
		args.CorrelationID = controls.CorrelationID
		if controls.IdempotencyKey != "" {
			if op.KeyRequired || op.Method == "GET" {
				return nil, validationError("this operation does not accept a key in options")
			}
			args.Key = controls.IdempotencyKey
		}
	}
	reply, err := session.execute(ctx, op, args)
	if err != nil {
		return nil, err
	}

	// The protocol pass retains field presence, including explicit false,
	// zero and null, which direct unmarshalling into a struct would conflate.
	decoder := json.NewDecoder(bytes.NewReader(reply.Data))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil || !check(document) {
		return nil, decodingError(reply.Meta, "incomplete API result for "+op.Path)
	}
	var data T
	if err := json.Unmarshal(reply.Data, &data); err != nil {
		return nil, decodingError(reply.Meta, "invalid API result for "+op.Path)
	}
	// Keep receiver URLs and one-time secrets in the explicitly typed fields.
	// Raw envelopes could otherwise duplicate these values in generic logs.
	switch any(data).(type) {
	case SubscriptionList, SubscriptionReceipt, EndpointResult:
		reply.Raw = nil
	}
	return &Result[T]{Data: data, Meta: reply.Meta, Raw: reply.Raw}, nil
}
