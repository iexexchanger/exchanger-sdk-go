package exchanger

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
)

// response holds the exact successful envelope and the result subtree
// consumed by each domain's required-field checks and typed decoder.
type response struct {
	nonBody
	Data json.RawMessage
	Raw  json.RawMessage
	Meta Metadata
}

// readDocument applies separate byte limits to the wire representation
// and the decoded document. Negotiating gzip explicitly keeps compressed
// headers and empty members inside the same wire budget as payload bytes.
func (s *session) readDocument(ctx context.Context, reply *http.Response, meta Metadata) ([]byte, error) {
	limit := s.config.MaxResponseBytes
	if reply.ContentLength > limit {
		return nil, decodingError(meta, "response exceeds the byte limit")
	}
	encodings := reply.Header.Values("Content-Encoding")
	encoding := strings.ToLower(strings.TrimSpace(reply.Header.Get("Content-Encoding")))
	if len(encodings) > 1 || (encoding != "" && encoding != "identity" && encoding != "gzip") {
		return nil, decodingError(meta, "unsupported response encoding")
	}
	body, err := io.ReadAll(io.LimitReader(reply.Body, limit+1))
	if err != nil {
		return nil, transportFailure(ctx, meta, err)
	}
	if int64(len(body)) > limit {
		return nil, decodingError(meta, "response exceeds the byte limit")
	}
	if encoding != "gzip" {
		return body, nil
	}
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, decodingError(meta, "invalid gzip response")
	}
	defer reader.Close()
	decoded, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, decodingError(meta, "invalid gzip response")
	}
	if int64(len(decoded)) > limit {
		return nil, decodingError(meta, "decoded response exceeds the byte limit")
	}
	return decoded, nil
}

// decode checks JSON complexity before materializing result models. Unknown
// error codes and localized messages stay available to callers even when
// the SDK predates the server's error taxonomy.
func (s *session) decode(raw []byte, meta Metadata) (response, error) {
	if !jsoncheck.Object(raw, s.config.MaxResponseTokens, s.config.MaxResponseArrayItems) {
		return response{}, decodingError(meta, "invalid or excessively complex response document")
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil {
		return response{}, decodingError(meta, "invalid response envelope")
	}
	if err := meta.readMeta(envelope["meta"]); err != nil {
		return response{}, err
	}
	if bytes.Equal(envelope["message"], []byte("null")) || json.Unmarshal(envelope["message"], &meta.Message) != nil {
		return response{}, decodingError(meta, "missing or invalid response message")
	}
	switch string(envelope["state"]) {
	case "0":
		result := envelope["result"]
		if meta.HTTPStatus < 200 || meta.HTTPStatus >= 300 || result == nil || bytes.Equal(result, []byte("null")) {
			return response{}, decodingError(meta, "invalid success response")
		}
		return response{Data: result, Raw: raw, Meta: meta}, nil
	case "1":
		var status int
		if meta.HTTPStatus < 400 || meta.HTTPStatus > 599 || json.Unmarshal(envelope["code"], &status) != nil || status != meta.HTTPStatus {
			return response{}, decodingError(meta, "inconsistent API error status")
		}
		var failure map[string]json.RawMessage
		var code string
		if json.Unmarshal(envelope["error"], &failure) != nil || json.Unmarshal(failure["code"], &code) != nil || code == "" {
			return response{}, decodingError(meta, "invalid API error response")
		}
		// The enclosing document is already valid JSON. Inspect the exact token
		// without decoding installation-specific fields or rounding numeric IDs.
		details := failure["details"]
		if len(details) == 0 || (details[0] != '{' && !bytes.Equal(details, []byte("null"))) {
			return response{}, decodingError(meta, "missing or invalid API error details")
		}
		return response{}, &APIError{
			Meta: meta, Code: code, Message: meta.Message, Details: details, Raw: raw,
		}
	default:
		return response{}, decodingError(meta, "unknown or missing response state")
	}
}
