package exchanger

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// session holds validated client-wide settings. Each call builds its own
// request and signs only after the final target and body have been selected.
type session struct {
	nonBody
	origin    string
	config    Config
	transport http.RoundTripper
}

// arguments supplies the values bound by a domain method. Applications
// cannot override the method, destination or signing policy through this type.
type arguments struct {
	nonBody
	Path          map[string]string
	Query         url.Values
	JSON          json.RawMessage
	Upload        *Upload
	Key           string
	Locale        string
	CorrelationID string
}

// execute binds domain arguments to one operation and returns its validated
// result document, complete envelope and metadata. A cancelled context stops
// dispatch or body reads. A failed exchange returns a typed error without
// partially decoded data. RoundTrip avoids redirect handling and cookie jars.
func (s *session) execute(ctx context.Context, op operation.Definition, args arguments) (response, error) {
	if ctx == nil {
		return response{}, validationError("request context is required")
	}
	ctx, cancel := context.WithTimeout(ctx, s.config.Timeout)
	defer cancel()
	if ctx.Err() != nil {
		return response{}, transportFailure(ctx, Metadata{}, ctx.Err())
	}
	req, err := s.prepare(ctx, op, args)
	if err != nil {
		return response{}, err
	}
	if ctx.Err() != nil {
		return response{}, transportFailure(ctx, Metadata{}, ctx.Err())
	}
	reply, err := s.transport.RoundTrip(req)
	if err != nil {
		return response{}, transportFailure(ctx, Metadata{}, err)
	}
	if reply == nil || reply.Body == nil {
		return response{}, decodingError(Metadata{}, "transport returned an incomplete HTTP response")
	}
	defer reply.Body.Close()
	meta, err := headerMetadata(reply)
	if err != nil {
		return response{}, err
	}
	if reply.StatusCode >= 300 && reply.StatusCode < 400 {
		return response{}, decodingError(meta, "unexpected redirect")
	}
	data, err := s.readDocument(ctx, reply, meta)
	if err != nil {
		return response{}, err
	}
	return s.decode(data, meta)
}

// prepare returns a single-use request for the configured origin. It rejects
// missing credentials, inconsistent operation keys and invalid header values
// before processing the body. Public operations never receive credentials.
func (s *session) prepare(ctx context.Context, op operation.Definition, args arguments) (*http.Request, error) {
	if op.Signed && s.config.APIKey == "" {
		return nil, validationError("this operation requires API credentials")
	}
	if op.KeyRequired && args.Key == "" {
		return nil, validationError("an idempotency key is required")
	}
	if args.Key != "" && (!op.Signed || op.Method == http.MethodGet || !keyPattern.MatchString(args.Key)) {
		return nil, validationError("invalid idempotency key for this operation")
	}
	if !validLocale(args.Locale) || (args.CorrelationID != "" && !correlationPattern.MatchString(args.CorrelationID)) {
		return nil, validationError("invalid locale or correlation identifier")
	}
	path, err := bindPath(op.Path, args.Path)
	if err != nil {
		return nil, err
	}
	query, err := canonicalQuery(args.Query, s.config.MaxQueryPairs, s.config.MaxQueryBytes)
	if err != nil {
		return nil, err
	}
	payload, err := s.payload(op, args)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, op.Method, s.origin+path, bytes.NewReader(payload.wire))
	if err != nil {
		return nil, validationError("unable to construct request target")
	}
	req.URL.RawQuery = query
	// Even when a custom transport is installed, never provide a body
	// factory that could silently replay a signature after a failed write.
	req.GetBody = nil
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	if payload.mediaType != "" {
		req.Header.Set("Content-Type", payload.mediaType)
	}
	locale := args.Locale
	if locale == "" {
		locale = s.config.Locale
	}
	if locale != "" {
		req.Header.Set("X-Locale", locale)
	}
	if args.CorrelationID != "" {
		req.Header.Set("X-Correlation-Id", args.CorrelationID)
	}
	if args.Key != "" {
		req.Header.Set("Idempotency-Key", args.Key)
	}
	if op.Signed {
		s.sign(req, payload.signed)
	}
	return req, nil
}

// sign attaches authentication headers to a fully prepared request. Every
// invocation creates a fresh nonce, including a caller's explicit retry of
// an earlier operation with identical document bytes and key.
func (s *session) sign(req *http.Request, content []byte) {
	nonce := rand.Text()
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Authorization", "Bearer "+s.config.APIKey)
	req.Header.Set("X-Api-Signature-Version", "v2")
	req.Header.Set("X-Api-Timestamp", timestamp)
	req.Header.Set("X-Api-Nonce", nonce)
	req.Header.Set("X-Api-Signature", signature(req, content, timestamp, nonce, s.config.Secret))
}

// signature computes the v2 header from the final escaped target, exact
// payload bytes and attempt identifiers. The last line must exist even when
// the operation has no idempotency key. For multipart requests content is
// the file alone, excluding the form headers, separators and boundary.
func signature(req *http.Request, content []byte, timestamp, nonce, secret string) string {
	bodyHash := sha256.Sum256(content)
	canonical := strings.Join([]string{
		"v2", req.Method, req.URL.EscapedPath(), req.URL.RawQuery,
		hex.EncodeToString(bodyHash[:]), timestamp, nonce, req.Header.Get("Idempotency-Key"),
	}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = io.WriteString(mac, canonical)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// bindPath returns a complete escaped API path. Substituting segments once
// ensures an opaque argument cannot introduce another placeholder or slash.
// Missing, surplus, oversized and invalid arguments fail before dispatch.
func bindPath(template string, params map[string]string) (string, error) {
	segments := strings.Split(template, "/")
	bound := 0
	for index, part := range segments {
		if !strings.HasPrefix(part, "{") || !strings.HasSuffix(part, "}") {
			continue
		}
		name := part[1 : len(part)-1]
		value := params[name]
		if len(value) > 2048 || strings.TrimSpace(value) == "" || value == "." || value == ".." ||
			!utf8.ValidString(value) || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return "", validationError("invalid path identifier")
		}
		switch name {
		case "webhook", "event", "delivery":
			if !jsoncheck.UUID(value) {
				return "", validationError("webhook endpoints, events and deliveries require UUIDs")
			}
		case "route", "from", "to", "payout", "field":
			id, err := strconv.ParseInt(value, 10, 64)
			if err != nil || id <= 0 || strconv.FormatInt(id, 10) != value {
				return "", validationError("numeric path identifiers must be positive")
			}
		case "group":
			switch value {
			case "in", "out", "direction", "user":
			default:
				return "", validationError("invalid file field group")
			}
		}
		segments[index] = escapeComponent(value)
		bound++
	}
	path := "/api/v3" + strings.Join(segments, "/")
	if bound != len(params) || len(path) > 8192 {
		return "", validationError("invalid operation path")
	}
	return path, nil
}

// escapeComponent uses RFC 3986 unreserved bytes for both opaque path
// segments and query fields. Form-style plus signs would change the HMAC.
func escapeComponent(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

// canonicalQuery indexes repeated values and sorts entire encoded pairs,
// matching the server's canonicalization after parsing bracketed names.
// It rejects excess pairs and oversized encoded values without mutating
// the supplied parameters. Every separator counts against maxBytes.
func canonicalQuery(query url.Values, maxPairs, maxBytes int) (string, error) {
	if maxPairs < 1 || maxBytes < 1 {
		return "", validationError("query limits must be positive")
	}
	if len(query) > maxPairs {
		return "", validationError("too many query fields")
	}
	pairs := make([]string, 0, len(query))
	remaining := maxBytes
	for name, values := range query {
		if len(values) > maxPairs-len(pairs) {
			return "", validationError("too many query values")
		}
		if name == "" || len(name) > remaining {
			return "", validationError("invalid query name or encoded size")
		}
		for index, value := range values {
			if len(value) > remaining || !utf8.ValidString(value) {
				return "", validationError("invalid query value or encoded size")
			}
			field := name
			if len(values) > 1 {
				field += "[" + strconv.Itoa(index) + "]"
			}
			pair := escapeComponent(field) + "=" + escapeComponent(value)
			if len(pairs) > 0 {
				remaining--
			}
			remaining -= len(pair)
			if remaining < 0 {
				return "", validationError("query exceeds the encoded byte limit")
			}
			pairs = append(pairs, pair)
		}
	}
	slices.Sort(pairs)
	return strings.Join(pairs, "&"), nil
}
