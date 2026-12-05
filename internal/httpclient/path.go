package httpclient

import (
	"net/url"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

const maxPathSegmentBytes = 2 << 10
const maxEscapedPathBytes = 8 << 10

// EscapePathSegment bounds an opaque resource identifier before URL escaping
// can expand it or duplicate it into an operation path. The byte limit also
// admits non-ASCII identifiers without interpreting their character count.
func EscapePathSegment(identifier string) (string, error) {
	if len(identifier) > maxPathSegmentBytes {
		return "", &api.RequestError{Reason: "request path segment exceeds the size limit"}
	}

	return url.PathEscape(identifier), nil
}
