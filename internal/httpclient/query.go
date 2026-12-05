package httpclient

import (
	"math"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

const (
	maxQueryDepth        = 64
	defaultMaxQueryPairs = 1024
	defaultMaxQueryBytes = 64 << 10
)

// queryEncoder bounds both the work spent traversing caller input and the
// canonical bytes retained for signing and transmission.
type queryEncoder struct {
	pairs            []string
	maxPairs         int
	maxEncodedBytes  int64
	maxVisitedNodes  int64
	maxPathWorkBytes int64
	visitedNodes     int64
	pathWorkBytes    int64
	encodedBytes     int64
}

// queryPath keeps a nested parameter name as shared segments. Branches that
// contain only nil or empty values never materialize a long full name.
type queryPath struct {
	parent    *queryPath
	segment   string
	rawLength int64
}

// canonicalQuery encodes the exact parameters that are sent over HTTP and
// signed. PHP preserves numeric indices in bracket notation and compares the
// encoded pairs bytewise.
func canonicalQuery(query api.Query) (string, error) {
	return canonicalQueryWithLimits(query, defaultMaxQueryPairs, defaultMaxQueryBytes)
}

// canonicalQueryWithLimits produces the exact signed query while bounding
// emitted pairs, encoded bytes, and traversal of sparse nested collections.
// Limits must be positive. A collection wider than maxPairs is rejected even
// when some members would be omitted as nil values.
func canonicalQueryWithLimits(query api.Query, maxPairs int, maxEncodedBytes int64) (string, error) {
	if maxPairs <= 0 || maxEncodedBytes <= 0 {
		return "", &api.RequestError{Reason: "query limits must be positive"}
	}
	maxVisitedNodes := int64(0)
	if int64(maxPairs) > math.MaxInt64/maxQueryDepth {
		maxVisitedNodes = math.MaxInt64
	} else {
		maxVisitedNodes = int64(maxPairs) * maxQueryDepth
	}
	maxPathWorkBytes := int64(math.MaxInt64)
	if maxEncodedBytes <= math.MaxInt64/maxQueryDepth {
		maxPathWorkBytes = maxEncodedBytes * maxQueryDepth
	}
	encoder := queryEncoder{
		maxPairs: maxPairs, maxEncodedBytes: maxEncodedBytes,
		maxVisitedNodes: maxVisitedNodes, maxPathWorkBytes: maxPathWorkBytes,
	}
	if err := encoder.flatten(nil, reflect.ValueOf(query), 0); err != nil {
		return "", err
	}

	sort.Strings(encoder.pairs)
	return strings.Join(encoder.pairs, "&"), nil
}

// flatten appends a map, sequence or scalar value using explicit keys, while
// charging each visited value against a finite traversal budget.
func (encoder *queryEncoder) flatten(path *queryPath, value reflect.Value, depth int) error {
	if depth >= maxQueryDepth {
		return &api.RequestError{Reason: "query exceeds the supported nesting depth"}
	}
	if encoder.visitedNodes >= encoder.maxVisitedNodes {
		return &api.RequestError{Reason: "query exceeds the input traversal limit"}
	}
	encoder.visitedNodes++
	switch value.Kind() {
	case reflect.Invalid:
		return nil
	case reflect.Interface, reflect.Pointer:
		return encoder.flatten(path, value.Elem(), depth+1)
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return &api.RequestError{Reason: "query maps require string keys"}
		}
		if value.Len() > encoder.maxPairs {
			return &api.RequestError{Reason: "query exceeds the pair limit"}
		}
		for entries := value.MapRange(); entries.Next(); {
			key := entries.Key().String()
			child, err := encoder.childPath(path, key)
			if err != nil {
				return err
			}
			if !validQueryKey(key, path == nil) {
				return &api.RequestError{Reason: "query contains an invalid parameter name"}
			}
			if err := encoder.flatten(child, entries.Value(), depth+1); err != nil {
				return err
			}
		}
		return nil
	case reflect.Array, reflect.Slice:
		if value.Len() > encoder.maxPairs {
			return &api.RequestError{Reason: "query exceeds the pair limit"}
		}
		for index := range value.Len() {
			child, err := encoder.childPath(path, strconv.Itoa(index))
			if err != nil {
				return err
			}
			if err := encoder.flatten(child, value.Index(index), depth+1); err != nil {
				return err
			}
		}
		return nil
	default:
		text, err := scalarQuery(value)
		if err != nil {
			return err
		}
		return encoder.addPair(path, text)
	}
}

// childPath charges every proposed path against a cumulative work budget
// before key validation or allocation. The path retains a segment reference
// rather than copying the full parent name for sparse branches.
func (encoder *queryEncoder) childPath(parent *queryPath, segment string) (*queryPath, error) {
	segmentLength := int64(len(segment))
	if segmentLength > encoder.maxEncodedBytes {
		return nil, &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}
	rawLength := segmentLength
	if parent != nil {
		if parent.rawLength > encoder.maxEncodedBytes-2 ||
			segmentLength > encoder.maxEncodedBytes-parent.rawLength-2 {
			return nil, &api.RequestError{Reason: "query exceeds the encoded size limit"}
		}
		rawLength = parent.rawLength + 2 + segmentLength
	}
	if rawLength > encoder.maxPathWorkBytes-encoder.pathWorkBytes {
		return nil, &api.RequestError{Reason: "query exceeds the input traversal limit"}
	}
	encoder.pathWorkBytes += rawLength
	return &queryPath{parent: parent, segment: segment, rawLength: rawLength}, nil
}

// addPair measures the exact RFC 3986 length of the segmented name before
// materializing it, then charges the pair before retaining its encoded form.
func (encoder *queryEncoder) addPair(path *queryPath, text string) error {
	if len(encoder.pairs) >= encoder.maxPairs {
		return &api.RequestError{Reason: "query exceeds the pair limit"}
	}
	if path == nil {
		return &api.RequestError{Reason: "query contains an invalid parameter name"}
	}
	remaining := encoder.maxEncodedBytes - encoder.encodedBytes
	separatorBytes := int64(0)
	if len(encoder.pairs) > 0 {
		separatorBytes = 1
	}
	if remaining <= separatorBytes {
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}
	remaining -= separatorBytes
	if remaining < 1 || path.rawLength > remaining-1 {
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}

	var segments [maxQueryDepth]*queryPath
	segmentCount := 0
	for current := path; current != nil; current = current.parent {
		if segmentCount >= len(segments) {
			return &api.RequestError{Reason: "query exceeds the supported nesting depth"}
		}
		segments[segmentCount] = current
		segmentCount++
	}
	nameBudget := remaining - 1
	nameLength := int64(0)
	for index := segmentCount - 1; index >= 0; index-- {
		if index != segmentCount-1 {
			if nameLength > nameBudget-6 {
				return &api.RequestError{Reason: "query exceeds the encoded size limit"}
			}
			nameLength += 6 // The brackets are %5B and %5D on the wire.
		}
		segmentLength, fits := encodedQueryLength(segments[index].segment, nameBudget-nameLength)
		if !fits {
			return &api.RequestError{Reason: "query exceeds the encoded size limit"}
		}
		nameLength += segmentLength
	}
	valueLength, fits := encodedQueryLength(text, remaining-nameLength-1)
	if !fits {
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}

	if nameLength > math.MaxInt {
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}
	var nameBuilder strings.Builder
	nameBuilder.Grow(int(nameLength))
	for index := segmentCount - 1; index >= 0; index-- {
		if index != segmentCount-1 {
			nameBuilder.WriteString("%5B")
		}
		nameBuilder.WriteString(escapeQuery(segments[index].segment))
		if index != segmentCount-1 {
			nameBuilder.WriteString("%5D")
		}
	}
	escapedName := nameBuilder.String()
	escapedText := escapeQuery(text)
	if int64(len(escapedName)) != nameLength || int64(len(escapedText)) != valueLength {
		// Keep the limit safe if the standard library's escaping rules change.
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}

	encoder.encodedBytes += separatorBytes + nameLength + 1 + valueLength
	encoder.pairs = append(encoder.pairs, escapedName+"="+escapedText)
	return nil
}

// encodedQueryLength counts RFC 3986 bytes without allocating an escaped
// string. It stops as soon as the remaining byte budget is exceeded.
func encodedQueryLength(value string, limit int64) (int64, bool) {
	length := int64(0)
	for index := 0; index < len(value); index++ {
		width := int64(3)
		char := value[index]
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || char == '-' || char == '_' || char == '.' || char == '~' {
			width = 1
		}
		if length > limit-width {
			return 0, false
		}
		length += width
	}
	return length, true
}

// validQueryKey rejects names PHP would rewrite, split or treat as an implicit index.
func validQueryKey(key string, topLevel bool) bool {
	if !utf8.ValidString(key) || strings.TrimSpace(key) == "" || strings.ContainsAny(key, "[]\x00") {
		return false
	}
	return !topLevel || !strings.ContainsAny(key, ". ")
}

// scalarQuery formats values using their wire representation.
func scalarQuery(value reflect.Value) (string, error) {
	switch value.Kind() {
	case reflect.String:
		return value.String(), nil
	case reflect.Bool:
		if value.Bool() {
			return "1", nil
		}
		return "0", nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(value.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(value.Uint(), 10), nil
	case reflect.Float32, reflect.Float64:
		number := value.Float()
		if !math.IsNaN(number) && !math.IsInf(number, 0) {
			return strconv.FormatFloat(number, 'f', -1, value.Type().Bits()), nil
		}
	}

	return "", &api.RequestError{Reason: "query values must be scalar values, maps, or lists"}
}

// escapeQuery encodes a component as RFC 3986 without treating spaces as plus signs.
func escapeQuery(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}
