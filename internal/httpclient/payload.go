package httpclient

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/textproto"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

const defaultMaxUploadBytes int64 = 64 << 20
const maxUploadMetadataBytes = 8 << 10

// payload holds the exact request entity and the digest used for signing.
// An upload reader joins small multipart framing slices around the caller's
// unchanged file bytes without allocating a second full file-sized buffer.
type payload struct {
	reader      io.Reader
	size        int64
	contentType string
	digest      [sha256.Size]byte
}

// preparePayload encodes a JSON body once or constructs the one-file multipart
// body accepted by the upload endpoints. The file limit is checked before
// any file bytes are copied or hashed. JSON is bounded before cloning raw
// bytes or encoding typed input.
func preparePayload(body any, file *api.Upload, maxUploadBytes, maxRequestBytes int64) (payload, error) {
	if file != nil {
		if body != nil {
			return payload{}, &api.RequestError{Reason: "a file upload cannot include a JSON body"}
		}
		return prepareUpload(*file, maxUploadBytes)
	}

	if body == nil {
		return payload{reader: bytes.NewReader(nil), digest: sha256.Sum256(nil)}, nil
	}

	var contents []byte
	if raw, ok := body.(json.RawMessage); ok {
		// A raw document allows a caller to recover a write using the original
		// wire bytes. The normal JSON encoder can compact or escape those bytes.
		if int64(len(raw)) > maxRequestBytes {
			return payload{}, &api.RequestError{Reason: "JSON request exceeds the size limit"}
		}
		if !json.Valid(raw) {
			return payload{}, &api.RequestError{Reason: "request body does not contain valid JSON"}
		}
		if !withinJSONTokenLimit(raw, maxRequestNodes) {
			return payload{}, &api.RequestError{Reason: "JSON request exceeds the complexity limit"}
		}
		contents = bytes.Clone(raw)
	} else {
		encoded, err := MarshalJSONWithLimit(body, maxRequestBytes)
		if err != nil {
			return payload{}, err
		}
		contents = encoded
	}

	return payload{
		reader: bytes.NewReader(contents), size: int64(len(contents)),
		contentType: "application/json", digest: sha256.Sum256(contents),
	}, nil
}

// prepareUpload creates one file part. The canonical digest covers the file
// bytes, rather than the boundary or multipart headers. The byte and header
// budgets run before constructing the bounded multipart framing.
func prepareUpload(file api.Upload, maxUploadBytes int64) (payload, error) {
	if int64(len(file.Content)) > maxUploadBytes {
		return payload{}, &api.RequestError{Reason: "upload exceeds the file size limit"}
	}
	if len(file.Filename) > maxUploadMetadataBytes ||
		len(file.ContentType) > maxUploadMetadataBytes-len(file.Filename) {
		return payload{}, &api.RequestError{Reason: "upload metadata exceeds the size limit"}
	}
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

	var framing bytes.Buffer
	writer := multipart.NewWriter(&framing)
	disposition := `form-data; name="file"; filename=` + strconv.Quote(file.Filename)
	header := textproto.MIMEHeader{
		"Content-Disposition": {disposition},
		"Content-Type":        {contentType},
	}
	_, err := writer.CreatePart(header)
	if err != nil {
		return payload{}, &api.RequestError{Reason: "multipart file part could not be created"}
	}
	// Close writes only the final boundary. Resetting the buffer after cloning
	// the header keeps the original file out of the multipart allocation.
	preamble := bytes.Clone(framing.Bytes())
	framing.Reset()
	if err := writer.Close(); err != nil {
		return payload{}, &api.RequestError{Reason: "multipart body could not be completed"}
	}
	closingBoundary := bytes.Clone(framing.Bytes())
	framingBytes := int64(len(preamble)) + int64(len(closingBoundary))
	if int64(len(file.Content)) > math.MaxInt64-framingBytes {
		return payload{}, &api.RequestError{Reason: "multipart body exceeds the supported size"}
	}

	return payload{
		reader: io.MultiReader(
			bytes.NewReader(preamble), bytes.NewReader(file.Content), bytes.NewReader(closingBoundary),
		),
		size:        framingBytes + int64(len(file.Content)),
		contentType: writer.FormDataContentType(),
		digest:      sha256.Sum256(file.Content),
	}, nil
}
