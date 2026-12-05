package httpclient

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

var decodedProbeCalls atomic.Int32

// decodingProbe records whether typed JSON decoding began after the response
// complexity preflight. Its value is intentionally unimportant to the test.
type decodingProbe struct{}

// UnmarshalJSON records one typed decode of the synthetic response.
func (*decodingProbe) UnmarshalJSON(_ []byte) error {
	decodedProbeCalls.Add(1)
	return nil
}

// TestResponseTokenLimitRunsBeforeTypedDecoding checks the exact configured
// boundary and proves that a rejected response never reaches its result type.
func TestResponseTokenLimitRunsBeforeTypedDecoding(t *testing.T) {
	const responseBody = `{"state":0,"message":"OK","result":[0,0,0],"meta":{"request_id":"token-request","correlation_id":"token-request","timestamp":"2026-11-21T18:40:40Z"}}`
	const exactTokens int64 = 18
	if !json.Valid([]byte(responseBody)) || !withinJSONTokenLimit([]byte(responseBody), exactTokens) ||
		withinJSONTokenLimit([]byte(responseBody), exactTokens-1) {
		t.Fatal("test fixture does not have the expected JSON token count")
	}

	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-Request-Id", "token-header")
		if _, err := io.WriteString(writer, responseBody); err != nil {
			t.Error(err)
		}
	})
	config := *executor.config
	config.MaxResponseTokens = exactTokens - 1
	limited := New(config)
	decodedProbeCalls.Store(0)
	_, err := Do[decodingProbe](t.Context(), limited, Request{Method: http.MethodGet, Path: "/public/catalog"})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "API response exceeds the complexity limit" ||
		protocolError.Metadata.RequestID != "token-header" || decodedProbeCalls.Load() != 0 {
		t.Fatalf("over-limit response reached typed decoding: error=%#v, calls=%d", err, decodedProbeCalls.Load())
	}

	config.MaxResponseTokens = exactTokens
	exact := New(config)
	if _, err := Do[decodingProbe](t.Context(), exact, Request{Method: http.MethodGet, Path: "/public/catalog"}); err != nil || decodedProbeCalls.Load() != 1 {
		t.Fatalf("response at exact token limit failed: error=%v, calls=%d", err, decodedProbeCalls.Load())
	}
}

// TestDefaultResponseTokenLimitStopsDenseArrays verifies that a compact result
// below the byte cap cannot allocate a much larger typed slice by default.
func TestDefaultResponseTokenLimitStopsDenseArrays(t *testing.T) {
	result := "[" + strings.Repeat("0,", int(defaultMaxResponseTokens)) + "0]"
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-Request-Id", "dense-result")
		_, err := io.WriteString(writer, `{"state":0,"message":"OK","result":`+result+`,"meta":{"request_id":"dense-result","correlation_id":"dense-result","timestamp":"2026-11-21T18:40:40Z"}}`)
		if err != nil {
			t.Error(err)
		}
	})
	if executor.config.MaxResponseBytes != 16<<20 || executor.config.MaxResponseTokens != defaultMaxResponseTokens {
		t.Fatalf("unexpected default response budgets: bytes=%d, tokens=%d",
			executor.config.MaxResponseBytes, executor.config.MaxResponseTokens)
	}
	_, err := Do[[]int](t.Context(), executor, Request{Method: http.MethodGet, Path: "/public/catalog"})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "API response exceeds the complexity limit" ||
		protocolError.Metadata.RequestID != "dense-result" {
		t.Fatalf("dense result error = %#v, want complexity limit with header metadata", err)
	}
}

// TestResponseTokenScannerTreatsStringsAndNumbersAsSingleValues ensures the
// budget ignores escaped structural characters and long numeric spellings.
func TestResponseTokenScannerTreatsStringsAndNumbersAsSingleValues(t *testing.T) {
	const body = `{"key":"escaped \" [ ] { } , : true","number":12345678901234567890}`
	if !json.Valid([]byte(body)) || !withinJSONTokenLimit([]byte(body), 5) ||
		withinJSONTokenLimit([]byte(body), 4) {
		t.Fatal("escaped string or number digits changed the JSON token count")
	}
}

// TestResponseTokenLimitKeepsWireSizeBound checks the independent byte cap
// still rejects a large string even when it contains very few JSON tokens.
func TestResponseTokenLimitKeepsWireSizeBound(t *testing.T) {
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("X-Request-Id", "large-string")
		_, err := io.WriteString(writer, `{"state":0,"message":"OK","result":"`+
			strings.Repeat("x", 1024)+`","meta":{"request_id":"large-string","correlation_id":"large-string","timestamp":"2026-11-21T18:40:40Z"}}`)
		if err != nil {
			t.Error(err)
		}
	})
	config := *executor.config
	config.MaxResponseBytes = 512
	config.Timeout = time.Second
	limited := New(config)
	_, err := Do[string](t.Context(), limited, Request{Method: http.MethodGet, Path: "/public/catalog"})
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != "API response exceeds the size limit" {
		t.Fatalf("large string error = %#v, want byte limit", err)
	}
}
