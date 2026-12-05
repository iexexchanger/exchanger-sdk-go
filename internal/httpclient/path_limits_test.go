package httpclient

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestEscapePathSegmentBoundsInputBeforeExpansion keeps untrusted identifiers
// out of URL escaping when they exceed the raw-byte budget.
func TestEscapePathSegmentBoundsInputBeforeExpansion(t *testing.T) {
	accepted := strings.Repeat("%", maxPathSegmentBytes)
	escaped, err := EscapePathSegment(accepted)
	if err != nil || escaped != strings.Repeat("%25", maxPathSegmentBytes) {
		t.Fatalf("boundary segment length = %d, error = %v", len(escaped), err)
	}

	_, err = EscapePathSegment(accepted + "%")
	assertPathRequestError(t, err, "request path segment exceeds the size limit")

	_, err = EscapePathSegment(strings.Repeat("%", 2<<20))
	assertPathRequestError(t, err, "request path segment exceeds the size limit")
}

// TestOperationURLBoundsWholePathBeforeCopies checks the exact wire-path
// boundary and preserves escaping and navigation validation for short paths.
func TestOperationURLBoundsWholePathBeforeCopies(t *testing.T) {
	origin := url.URL{Scheme: "https", Host: "example.test"}
	path := "/" + strings.Repeat("x", maxEscapedPathBytes-len("/api/v3")-1)
	endpoint, err := operationURL(origin, path, nil, defaultMaxQueryPairs, defaultMaxQueryBytes)
	if err != nil || len(endpoint.EscapedPath()) != maxEscapedPathBytes {
		t.Fatalf("boundary path length = %d, error = %v", len(endpoint.EscapedPath()), err)
	}

	_, err = operationURL(origin, path+"x", nil, defaultMaxQueryPairs, defaultMaxQueryBytes)
	assertPathRequestError(t, err, "request path exceeds the size limit")

	escaped, err := EscapePathSegment("a/b%")
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err = operationURL(origin, "/public/contracts/"+escaped, nil, defaultMaxQueryPairs, defaultMaxQueryBytes)
	if err != nil || endpoint.EscapedPath() != "/api/v3/public/contracts/a%2Fb%25" {
		t.Fatalf("escaped path = %q, error = %v", endpoint.EscapedPath(), err)
	}

	_, err = operationURL(origin, "/public/contracts/..", nil, defaultMaxQueryPairs, defaultMaxQueryBytes)
	assertPathRequestError(t, err, "request path contains a navigation segment")
}

// assertPathRequestError verifies that path limits fail locally with a stable,
// caller-readable reason and without exposing the rejected identifier.
func assertPathRequestError(t *testing.T, err error, reason string) {
	t.Helper()
	var requestError *api.RequestError
	if !errors.As(err, &requestError) || requestError.Reason != reason {
		t.Fatalf("path error = %v, want RequestError reason %q", err, reason)
	}
}
