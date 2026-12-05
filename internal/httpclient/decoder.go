package httpclient

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

const defaultMaxResponseBytes int64 = 16 << 20
const defaultMaxResponseTokens int64 = 100_000
const responseSizeLimitReason = "API response exceeds the size limit"

// envelope holds the common v3 response fields until a result type is selected.
type envelope struct {
	State   *int            `json:"state"`
	Message *string         `json:"message"`
	Result  json.RawMessage `json:"result"`
	Error   *errorPayload   `json:"error"`
	Meta    *api.Metadata   `json:"meta"`
}

// errorPayload holds the stable code and optional details of a v3 API error.
type errorPayload struct {
	Code    string          `json:"code"`
	Details json.RawMessage `json:"details"`
}

// decode distinguishes a valid API error from a malformed response and a read
// failure. Byte, token, and per-array budgets run before envelope decoding;
// paginated result arrays are checked again before typed decoding. It retains
// tracing headers even when a proxy returns a non-API body.
func decode[T any](response *http.Response, maxResponseBytes, maxResponseTokens, maxResponseArrayItems, maxResultItems int64, maxResultItemsField string) (api.Response[T], error) {
	var result api.Response[T]
	metadata := headerMetadata(response)
	body, err := readBoundedResponseBody(response, maxResponseBytes, metadata)
	if err != nil {
		return result, err
	}
	if !withinJSONTokenLimit(body, maxResponseTokens) {
		return result, &api.ProtocolError{Reason: "API response exceeds the complexity limit", Metadata: metadata}
	}
	if !withinJSONResponseArrayLimit(body, maxResponseArrayItems) {
		return result, &api.ProtocolError{Reason: "API response exceeds the array item limit", Metadata: metadata}
	}

	var decoded envelope
	if err := json.Unmarshal(body, &decoded); err != nil || decoded.State == nil || decoded.Message == nil {
		return result, &api.ProtocolError{Reason: "invalid API response envelope", Metadata: metadata}
	}
	if decoded.Meta == nil || decoded.Meta.RequestID == "" ||
		decoded.Meta.CorrelationID == "" || decoded.Meta.Timestamp.IsZero() {
		return result, &api.ProtocolError{Reason: "invalid API response metadata", Metadata: metadata}
	}
	metadata.RequestID = decoded.Meta.RequestID
	metadata.CorrelationID = decoded.Meta.CorrelationID
	metadata.Timestamp = decoded.Meta.Timestamp
	metadata.Pagination = decoded.Meta.Pagination
	metadata.Filters = decoded.Meta.Filters
	metadata.Sort = decoded.Meta.Sort
	metadata.Summary = decoded.Meta.Summary

	switch {
	case *decoded.State == 1 && response.StatusCode >= 400 && decoded.Error != nil && decoded.Error.Code != "":
		return result, &api.APIError{
			Code: decoded.Error.Code, Message: *decoded.Message,
			Details: decoded.Error.Details, Metadata: metadata,
		}
	case *decoded.State == 0 && response.StatusCode >= 200 && response.StatusCode < 300 && decoded.Result != nil:
		if bytes.Equal(bytes.TrimSpace(decoded.Result), []byte("null")) {
			return result, &api.ProtocolError{Reason: "invalid API result", Metadata: metadata}
		}
		if !withinResultItemLimit(decoded.Result, maxResultItems) ||
			!withinResultFieldItemLimit(decoded.Result, maxResultItemsField, maxResultItems) {
			return result, &api.ProtocolError{Reason: "API result exceeds the page size limit", Metadata: metadata}
		}
		if err := json.Unmarshal(decoded.Result, &result.Result); err != nil {
			return api.Response[T]{}, &api.ProtocolError{Reason: "invalid API result", Metadata: metadata}
		}
		result.RawResult = decoded.Result
		result.Message = *decoded.Message
		result.Metadata = metadata
		return result, nil
	default:
		return result, &api.ProtocolError{Reason: "unexpected API response state or HTTP status", Metadata: metadata}
	}
}

// readBoundedResponseBody limits both compressed wire bytes and decoded JSON
// bytes. The SDK's own transports leave gzip untouched; a caller-provided
// transport that already decoded a response must enforce its own wire limit.
func readBoundedResponseBody(response *http.Response, maxResponseBytes int64, metadata api.Metadata) ([]byte, error) {
	var reader io.Reader = response.Body
	var compressed *io.LimitedReader

	if !response.Uncompressed {
		encodings := response.Header.Values("Content-Encoding")
		if len(encodings) > 1 {
			return nil, &api.ProtocolError{Reason: "unsupported API response encoding", Metadata: metadata}
		}
		if len(encodings) == 1 {
			switch strings.ToLower(strings.TrimSpace(encodings[0])) {
			case "", "identity":
			case "gzip":
				// A multistream gzip reader consumes concatenated members, including
				// members that emit no JSON bytes. Limit its input independently.
				compressed = &io.LimitedReader{R: response.Body, N: maxResponseBytes + 1}
				gzipReader, err := gzip.NewReader(compressed)
				if compressed.N == 0 {
					return nil, &api.ProtocolError{Reason: responseSizeLimitReason, Metadata: metadata}
				}
				if err != nil {
					return nil, gzipResponseReadError(err, metadata)
				}
				defer gzipReader.Close()
				reader = gzipReader
			default:
				return nil, &api.ProtocolError{Reason: "unsupported API response encoding", Metadata: metadata}
			}
		}
	}

	body, err := io.ReadAll(io.LimitReader(reader, maxResponseBytes+1))
	if compressed != nil && compressed.N == 0 {
		return nil, &api.ProtocolError{Reason: responseSizeLimitReason, Metadata: metadata}
	}
	if int64(len(body)) > maxResponseBytes {
		return nil, &api.ProtocolError{Reason: responseSizeLimitReason, Metadata: metadata}
	}
	if err != nil {
		if compressed != nil {
			return nil, gzipResponseReadError(err, metadata)
		}
		return nil, &api.TransportError{Err: err, Metadata: metadata}
	}
	return body, nil
}

// gzipResponseReadError distinguishes invalid compressed response bytes from
// errors returned by the underlying transport during a response body read.
func gzipResponseReadError(err error, metadata api.Metadata) error {
	var corruptInput flate.CorruptInputError
	if errors.Is(err, gzip.ErrHeader) || errors.Is(err, gzip.ErrChecksum) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.As(err, &corruptInput) {
		return &api.ProtocolError{Reason: "invalid API response compression", Metadata: metadata}
	}
	return &api.TransportError{Err: err, Metadata: metadata}
}

// withinJSONTokenLimit counts collection nodes, object keys, and scalar values
// in JSON bytes without allocating a decoded tree. Syntax is checked afterward.
// Escaped string content and number digits do not consume additional tokens.
// This preflight bound runs before a compact array can grow typed metadata or
// a typed result.
func withinJSONTokenLimit(raw []byte, limit int64) bool {
	_, withinLimit := countJSONTokens(raw, limit)
	return withinLimit
}

// countJSONTokens counts collection nodes and scalar values without building
// a decoded tree. Callers can charge several raw fragments to one budget.
func countJSONTokens(raw []byte, limit int64) (int64, bool) {
	var tokens int64
	inString := false
	inNumber := false
	escaped := false
	for _, current := range raw {
		if inString {
			switch {
			case escaped:
				escaped = false
			case current == '\\':
				escaped = true
			case current == '"':
				inString = false
			}
			continue
		}
		if inNumber {
			switch current {
			case ',', ']', '}', ' ', '\t', '\r', '\n':
				inNumber = false
			default:
				continue
			}
		}
		switch current {
		case '"':
			inString = true
		case '[', '{', 't', 'f', 'n':
			// Each opening collection and JSON literal is one value token.
		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			inNumber = true
		default:
			continue
		}
		if tokens >= limit {
			return tokens, false
		}
		tokens++
	}
	return tokens, true
}

// headerMetadata collects tracing and admission headers before JSON decoding.
// These headers remain accessible on transport and protocol errors.
func headerMetadata(response *http.Response) api.Metadata {
	headers := response.Header
	return api.Metadata{
		RequestID:           headers.Get("X-Request-Id"),
		CorrelationID:       headers.Get("X-Correlation-Id"),
		HTTPStatus:          response.StatusCode,
		RetryAfter:          headers.Get("Retry-After"),
		IdempotencyReplayed: strings.EqualFold(headers.Get("Idempotency-Replayed"), "true"),
		RateLimit:           readRateLimit(headers),
		Quota:               readQuota(headers),
	}
}

// readRateLimit decodes the installed API's gateway rate headers when present.
func readRateLimit(headers http.Header) *api.RateLimit {
	limit := parseHeaderInt(headers.Get("X-RateLimit-Limit"))
	remaining := parseHeaderInt(headers.Get("X-RateLimit-Remaining"))
	reset := parseHeaderInt(headers.Get("X-RateLimit-Reset"))
	if limit == nil && remaining == nil && reset == nil {
		return nil
	}
	return &api.RateLimit{Limit: limit, Remaining: remaining, ResetAfterSeconds: reset}
}

// readQuota captures both quota periods and preserves an unlimited allowance.
func readQuota(headers http.Header) *api.Quota {
	quota := api.Quota{
		Period:         headers.Get("X-Api-Quota-Period"),
		Limit:          headers.Get("X-Api-Quota-Limit"),
		Used:           parseHeaderInt(headers.Get("X-Api-Quota-Used")),
		Remaining:      headers.Get("X-Api-Quota-Remaining"),
		ResetAt:        headers.Get("X-Api-Quota-Reset"),
		MonthLimit:     headers.Get("X-Api-Quota-Month-Limit"),
		MonthRemaining: headers.Get("X-Api-Quota-Month-Remaining"),
		MonthResetAt:   headers.Get("X-Api-Quota-Month-Reset"),
	}
	if quota == (api.Quota{}) {
		return nil
	}
	return &quota
}

// parseHeaderInt returns a nonnegative limit or nil for an unavailable header.
func parseHeaderInt(value string) *int64 {
	count, err := strconv.ParseInt(value, 10, 64)
	if err != nil || count < 0 {
		return nil
	}
	return &count
}
