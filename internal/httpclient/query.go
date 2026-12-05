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
	pairs           []string
	maxPairs        int
	maxEncodedBytes int64
	maxVisitedNodes int64
	visitedNodes    int64
	encodedBytes    int64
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
	encoder := queryEncoder{
		maxPairs: maxPairs, maxEncodedBytes: maxEncodedBytes,
		maxVisitedNodes: maxVisitedNodes,
	}
	if err := encoder.flatten("", reflect.ValueOf(query), 0); err != nil {
		return "", err
	}

	sort.Strings(encoder.pairs)
	return strings.Join(encoder.pairs, "&"), nil
}

// flatten appends a map, sequence or scalar value using explicit keys, while
// charging each visited value against a finite traversal budget.
func (encoder *queryEncoder) flatten(name string, value reflect.Value, depth int) error {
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
		return encoder.flatten(name, value.Elem(), depth+1)
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return &api.RequestError{Reason: "query maps require string keys"}
		}
		if value.Len() > encoder.maxPairs {
			return &api.RequestError{Reason: "query exceeds the pair limit"}
		}
		for entries := value.MapRange(); entries.Next(); {
			key := entries.Key().String()
			if int64(len(key)) > encoder.maxEncodedBytes {
				return &api.RequestError{Reason: "query exceeds the encoded size limit"}
			}
			if !validQueryKey(key, name == "") {
				return &api.RequestError{Reason: "query contains an invalid parameter name"}
			}
			field, err := encoder.childName(name, key)
			if err != nil {
				return err
			}
			if err := encoder.flatten(field, entries.Value(), depth+1); err != nil {
				return err
			}
		}
		return nil
	case reflect.Array, reflect.Slice:
		if value.Len() > encoder.maxPairs {
			return &api.RequestError{Reason: "query exceeds the pair limit"}
		}
		for index := range value.Len() {
			field, err := encoder.childName(name, strconv.Itoa(index))
			if err != nil {
				return err
			}
			if err := encoder.flatten(field, value.Index(index), depth+1); err != nil {
				return err
			}
		}
		return nil
	default:
		text, err := scalarQuery(value)
		if err != nil {
			return err
		}
		return encoder.addPair(name, text)
	}
}

// childName rejects a nested name before concatenation if its unescaped bytes
// already exceed the maximum possible encoded query size.
func (encoder *queryEncoder) childName(parent, key string) (string, error) {
	if int64(len(parent)) > encoder.maxEncodedBytes || int64(len(key)) > encoder.maxEncodedBytes-int64(len(parent)) {
		return "", &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}
	if parent == "" {
		return key, nil
	}
	remaining := encoder.maxEncodedBytes - int64(len(parent)) - int64(len(key))
	if remaining < 2 {
		return "", &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}
	return parent + "[" + key + "]", nil
}

// addPair measures the exact RFC 3986 length before escaping either component,
// then charges the pair and separator before retaining the encoded string.
func (encoder *queryEncoder) addPair(name, text string) error {
	if len(encoder.pairs) >= encoder.maxPairs {
		return &api.RequestError{Reason: "query exceeds the pair limit"}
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
	if remaining < 1 {
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}
	nameLength, fits := encodedQueryLength(name, remaining-1)
	if !fits {
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}
	valueLength, fits := encodedQueryLength(text, remaining-nameLength-1)
	if !fits {
		return &api.RequestError{Reason: "query exceeds the encoded size limit"}
	}

	escapedName := escapeQuery(name)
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
