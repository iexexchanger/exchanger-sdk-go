package exchanger

import (
	"bytes"
	"encoding/json"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Request complexity is checked both before encoding typed inputs and on
// the final document. One object member costs at least a key and a value.
const (
	maxInputTokens     = 100_000
	maxInputArrayItems = 10_000
)

// Upload holds one file. Use a filename without path components and leave
// ContentType empty for application/octet-stream. Do not mutate Data during
// the request. Retain the original file and operation key for explicit retries.
type Upload struct {
	nonBody
	Filename    string
	ContentType string
	Data        []byte
}

// requestPayload separates the bytes sent on the wire from the bytes
// covered by the digest. Only single-file uploads use different values.
type requestPayload struct {
	wire      []byte
	signed    []byte
	mediaType string
}

// payload enforces the operation's body policy before constructing HTTP
// headers. It never reformats a saved JSON document or invents a body.
func (s *session) payload(op operation.Definition, args arguments) (requestPayload, error) {
	switch op.Body {
	case "none":
		if args.Upload == nil && args.JSON == nil {
			return requestPayload{}, nil
		}
	case "json":
		if args.Upload == nil {
			if args.JSON == nil && op == operation.SubscriptionsTest {
				return requestPayload{}, nil
			}
			if err := validateJSON(args.JSON, s.config.MaxRequestBytes); err != nil {
				return requestPayload{}, err
			}
			return requestPayload{wire: args.JSON, signed: args.JSON, mediaType: "application/json"}, nil
		}
	case "multipart":
		if args.JSON == nil && args.Upload != nil {
			return args.Upload.encode(s.config.MaxUploadBytes)
		}
	}
	return requestPayload{}, validationError("request body does not match this operation")
}

// validateJSON checks the byte budget before decoding any token. A replay
// must be a single object with unique field names at all nesting levels.
func validateJSON(body json.RawMessage, maxBytes int64) error {
	return validateJSONFields(body, maxBytes, nil)
}

// validateJSONFields checks a saved document without materializing a second
// copy. A field predicate restricts the root while the byte and complexity
// limits still apply to every nested value.
func validateJSONFields(body json.RawMessage, maxBytes int64, allowed func(string) bool) error {
	if int64(len(body)) > maxBytes {
		return validationError("JSON request exceeds the byte limit")
	}
	if !jsoncheck.ObjectWithFields(body, maxInputTokens, maxInputArrayItems, allowed) {
		return validationError("expected a bounded UTF-8 JSON object with unique, supported keys")
	}
	return nil
}

// encode emits exactly one binary form part. The prepared request uses a
// fixed Content-Length, while its signature covers just the original file.
func (file Upload) encode(maxBytes int64) (requestPayload, error) {
	if len(file.Data) == 0 || int64(len(file.Data)) > maxBytes {
		return requestPayload{}, validationError("empty file or file size limit exceeded")
	}
	name := file.Filename
	if len(name) > 255 || strings.TrimSpace(name) == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\\"") || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return requestPayload{}, validationError("invalid upload filename")
	}
	contentType := file.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if len(contentType) > 255 || !tokenPattern.MatchString(contentType) {
		return requestPayload{}, validationError("invalid upload content type")
	}
	media, params, err := mime.ParseMediaType(contentType)
	if err != nil || len(params) != 0 || !strings.Contains(media, "/") || strings.HasPrefix(media, "multipart/") {
		return requestPayload{}, validationError("invalid upload content type")
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	header.Set("Content-Type", contentType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return requestPayload{}, validationError("cannot construct multipart upload")
	}
	if _, err := part.Write(file.Data); err != nil {
		return requestPayload{}, validationError("cannot encode file")
	}
	if err := writer.Close(); err != nil {
		return requestPayload{}, validationError("cannot finalize file upload")
	}
	return requestPayload{wire: body.Bytes(), signed: file.Data, mediaType: writer.FormDataContentType()}, nil
}
