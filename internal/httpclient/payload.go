package httpclient

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// payload holds the exact request entity and the digest used for signing.
type payload struct {
	contents    []byte
	contentType string
	digest      [sha256.Size]byte
}

// preparePayload encodes a JSON body once or constructs the one-file multipart
// body accepted by the upload endpoints.
func preparePayload(body any, file *api.Upload) (payload, error) {
	if file != nil {
		if body != nil {
			return payload{}, &api.RequestError{Reason: "a file upload cannot include a JSON body"}
		}
		return prepareUpload(*file)
	}

	if body == nil {
		return payload{digest: sha256.Sum256(nil)}, nil
	}

	var contents []byte
	if raw, ok := body.(json.RawMessage); ok {
		// A raw document allows a caller to recover a write using the original
		// wire bytes. The normal JSON encoder can compact or escape those bytes.
		if !json.Valid(raw) {
			return payload{}, &api.RequestError{Reason: "request body does not contain valid JSON"}
		}
		contents = bytes.Clone(raw)
	} else {
		encoded, err := json.Marshal(body)
		if err != nil {
			return payload{}, &api.RequestError{Reason: "request body could not be encoded as JSON"}
		}
		contents = encoded
	}

	return payload{contents: contents, contentType: "application/json", digest: sha256.Sum256(contents)}, nil
}

// prepareUpload creates one file part. The canonical digest covers the file
// bytes, rather than the boundary or multipart headers.
func prepareUpload(file api.Upload) (payload, error) {
	if file.Filename == "" || file.Filename == "." || file.Filename == ".." ||
		!utf8.ValidString(file.Filename) || strings.ContainsAny(file.Filename, "/\\") ||
		strings.IndexFunc(file.Filename, unicode.IsControl) >= 0 {
		return payload{}, &api.RequestError{Reason: "upload filename must be a base name"}
	}

	contentType := file.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil ||
		!strings.Contains(mediaType, "/") || strings.ContainsAny(contentType, "\r\n\x00") {
		return payload{}, &api.RequestError{Reason: "upload content type must be a valid media type"}
	}

	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	disposition := `form-data; name="file"; filename=` + strconv.Quote(file.Filename)
	header := textproto.MIMEHeader{
		"Content-Disposition": {disposition},
		"Content-Type":        {contentType},
	}
	part, err := writer.CreatePart(header)
	if err != nil {
		return payload{}, &api.RequestError{Reason: "multipart file part could not be created"}
	}
	if _, err := part.Write(file.Content); err != nil {
		return payload{}, &api.RequestError{Reason: "multipart file could not be written"}
	}
	if err := writer.Close(); err != nil {
		return payload{}, &api.RequestError{Reason: "multipart body could not be completed"}
	}

	return payload{
		contents:    buffer.Bytes(),
		contentType: writer.FormDataContentType(),
		digest:      sha256.Sum256(file.Content),
	}, nil
}
