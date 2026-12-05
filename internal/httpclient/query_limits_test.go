package httpclient

import (
	"errors"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestEncodedQueryLengthMatchesWireEscaping checks all escaping classes,
// including percent-heavy values and multibyte UTF-8, at the exact limit.
func TestEncodedQueryLengthMatchesWireEscaping(t *testing.T) {
	for _, value := range []string{
		"", "Letters09-_.~", " !'()*+/=?@#&", "Русский текст", "\x00\xff",
	} {
		escaped := escapeQuery(value)
		length, fits := encodedQueryLength(value, int64(len(escaped)))
		if !fits || length != int64(len(escaped)) {
			t.Fatalf("encoded length for %q = %d, fits=%t; wire length=%d", value, length, fits, len(escaped))
		}
		if len(escaped) > 0 {
			if _, fits := encodedQueryLength(value, int64(len(escaped)-1)); fits {
				t.Fatalf("encoded length for %q fits one byte below wire length", value)
			}
		}
	}
}

// TestCanonicalQueryLimitBoundaries checks pair and exact encoded-byte limits
// without changing the byte sequence used in the request signature.
func TestCanonicalQueryLimitBoundaries(t *testing.T) {
	query := api.Query{"b": "2", "a": "1"}
	const expected = "a=1&b=2"
	encoded, err := canonicalQueryWithLimits(query, 2, int64(len(expected)))
	if err != nil || encoded != expected {
		t.Fatalf("canonical query = %q, error = %v, want %q", encoded, err, expected)
	}
	_, err = canonicalQueryWithLimits(query, 2, int64(len(expected)-1))
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")
	_, err = canonicalQueryWithLimits(query, 1, int64(len(expected)))
	assertQueryRequestError(t, err, "query exceeds the pair limit")

	escaped := api.Query{"filter": map[string]string{"city name": "+"}}
	const escapedExpected = "filter%5Bcity%20name%5D=%2B"
	encoded, err = canonicalQueryWithLimits(escaped, 1, int64(len(escapedExpected)))
	if err != nil || encoded != escapedExpected {
		t.Fatalf("escaped canonical query = %q, error = %v, want %q", encoded, err, escapedExpected)
	}
	_, err = canonicalQueryWithLimits(escaped, 1, int64(len(escapedExpected)-1))
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")

	for _, limits := range []struct {
		pairs int
		bytes int64
	}{{0, 1}, {1, 0}, {-1, 1}, {1, -1}} {
		_, err = canonicalQueryWithLimits(nil, limits.pairs, limits.bytes)
		assertQueryRequestError(t, err, "query limits must be positive")
	}
}

// TestCanonicalQueryDefaultBoundaries accepts the last byte and pair permitted
// by the default limits, then rejects one additional byte or collection entry.
func TestCanonicalQueryDefaultBoundaries(t *testing.T) {
	value := strings.Repeat("x", defaultMaxQueryBytes-len("q="))
	encoded, err := canonicalQuery(api.Query{"q": value})
	if err != nil || len(encoded) != defaultMaxQueryBytes {
		t.Fatalf("default byte boundary length = %d, error = %v", len(encoded), err)
	}
	_, err = canonicalQuery(api.Query{"q": value + "x"})
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")

	indices := make([]int, defaultMaxQueryPairs)
	encoded, err = canonicalQuery(api.Query{"ids": indices})
	if err != nil || strings.Count(encoded, "&")+1 != defaultMaxQueryPairs {
		t.Fatalf("default pair boundary count = %d, error = %v", strings.Count(encoded, "&")+1, err)
	}
	indices = append(indices, 0)
	_, err = canonicalQuery(api.Query{"ids": indices})
	assertQueryRequestError(t, err, "query exceeds the pair limit")
}

// TestCanonicalQueryRejectsWideAndEncodedInput keeps large collection breadth,
// nested names and percent expansion out of the escape/sort/join work.
func TestCanonicalQueryRejectsWideAndEncodedInput(t *testing.T) {
	wideMap := make(map[string]any, defaultMaxQueryPairs+1)
	for index := range defaultMaxQueryPairs + 1 {
		wideMap[strconv.Itoa(index)] = nil
	}
	_, err := canonicalQuery(api.Query{"filter": wideMap})
	assertQueryRequestError(t, err, "query exceeds the pair limit")

	_, err = canonicalQuery(api.Query{strings.Repeat("k", 2<<20): "x"})
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")
	_, err = canonicalQuery(api.Query{"q": strings.Repeat(" ", 22_000)})
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")

	parent := strings.Repeat("p", defaultMaxQueryBytes/2)
	child := strings.Repeat("c", defaultMaxQueryBytes/2)
	_, err = canonicalQuery(api.Query{parent: map[string]string{child: "x"}})
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")
}

// TestCanonicalQueryBoundsSparseTraversal stops deeply branching nil values
// even when they would emit no query pairs.
func TestCanonicalQueryBoundsSparseTraversal(t *testing.T) {
	var sparseTree func(int) any
	sparseTree = func(depth int) any {
		if depth == 0 {
			return nil
		}
		return map[string]any{"left": sparseTree(depth - 1), "right": sparseTree(depth - 1)}
	}
	_, err := canonicalQueryWithLimits(api.Query{"tree": sparseTree(7)}, 2, defaultMaxQueryBytes)
	assertQueryRequestError(t, err, "query exceeds the input traversal limit")
}

// TestSparseWidePathsStayWithinAllocationBudget prevents repeated copies of a
// long parent path for nil or empty branches that emit no query pairs.
func TestSparseWidePathsStayWithinAllocationBudget(t *testing.T) {
	largeParent := strings.Repeat("p", 60<<10)
	nilLeaves := make([]any, 512)
	emptyLeaves := make([]any, 512)
	wideLeaves := make([]any, 512)
	wideKey := strings.Repeat("k", 16<<10)
	for index := range emptyLeaves {
		emptyLeaves[index] = []any{}
		wideLeaves[index] = map[string]any{wideKey: nil}
	}
	cases := []struct {
		name  string
		query api.Query
	}{
		{name: "large parent with nil leaves", query: api.Query{largeParent: nilLeaves}},
		{name: "large parent with empty slices", query: api.Query{largeParent: emptyLeaves}},
		{name: "repeated wide nested keys", query: api.Query{"root": wideLeaves}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			_, err := canonicalQuery(test.query)
			runtime.ReadMemStats(&after)
			assertQueryRequestError(t, err, "query exceeds the input traversal limit")
			if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 4<<20 {
				t.Fatalf("sparse query allocated %d bytes, want at most 4 MiB", allocated)
			}
		})
	}

	executor := requestExecutor(t, func(http.ResponseWriter, *http.Request) {
		t.Error("sparse oversized query reached the installation")
	})
	_, err := Do[map[string]any](t.Context(), executor, Request{
		Method: http.MethodGet, Path: "/public/catalog", Query: api.Query{largeParent: nilLeaves},
	})
	assertQueryRequestError(t, err, "query exceeds the input traversal limit")
}

// TestOversizedQueryFailsBeforeHTTP verifies that the public request path
// returns a local error without connecting to the installation.
func TestOversizedQueryFailsBeforeHTTP(t *testing.T) {
	executor := requestExecutor(t, func(http.ResponseWriter, *http.Request) {
		t.Error("oversized query reached the installation")
	})
	_, err := Do[map[string]any](t.Context(), executor, Request{
		Method: http.MethodGet,
		Path:   "/public/catalog",
		Query:  api.Query{"q": strings.Repeat("x", defaultMaxQueryBytes)},
	})
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")
}

// TestCustomQueryLimitsFailBeforeHTTP checks that executor-specific limits
// apply before any request is constructed or sent to the installation.
func TestCustomQueryLimitsFailBeforeHTTP(t *testing.T) {
	base := requestExecutor(t, func(http.ResponseWriter, *http.Request) {
		t.Error("query beyond the custom limit reached the installation")
	})
	limited := New(Config{
		Origin: base.config.Origin, Timeout: time.Second,
		MaxQueryPairs: 1, MaxQueryBytes: 4,
	})
	_, err := Do[map[string]any](t.Context(), limited, Request{
		Method: http.MethodGet, Path: "/public/catalog", Query: api.Query{"a": "1", "b": "2"},
	})
	assertQueryRequestError(t, err, "query exceeds the pair limit")
	_, err = Do[map[string]any](t.Context(), limited, Request{
		Method: http.MethodGet, Path: "/public/catalog", Query: api.Query{"q": "long"},
	})
	assertQueryRequestError(t, err, "query exceeds the encoded size limit")
}

// assertQueryRequestError checks that a query is rejected locally with the
// expected reason rather than producing a network or protocol error.
func assertQueryRequestError(t *testing.T, err error, reason string) {
	t.Helper()
	requestError, ok := errors.AsType[*api.RequestError](err)
	if !ok || requestError.Reason != reason {
		t.Fatalf("error = %#v, want request error %q", err, reason)
	}
}
