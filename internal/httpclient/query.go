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

const maxQueryDepth = 64

// canonicalQuery encodes the exact parameters that are sent over HTTP and
// signed. PHP preserves numeric indices in bracket notation and compares the
// encoded pairs bytewise.
func canonicalQuery(query api.Query) (string, error) {
	var pairs []string
	if err := flattenQuery(&pairs, "", reflect.ValueOf(query), 0); err != nil {
		return "", err
	}

	sort.Strings(pairs)
	return strings.Join(pairs, "&"), nil
}

// flattenQuery appends a map, sequence or scalar value using explicit keys.
func flattenQuery(pairs *[]string, name string, value reflect.Value, depth int) error {
	if depth >= maxQueryDepth {
		return &api.RequestError{Reason: "query exceeds the supported nesting depth"}
	}
	switch value.Kind() {
	case reflect.Invalid:
		return nil
	case reflect.Interface, reflect.Pointer:
		return flattenQuery(pairs, name, value.Elem(), depth+1)
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return &api.RequestError{Reason: "query maps require string keys"}
		}
		for entries := value.MapRange(); entries.Next(); {
			key := entries.Key().String()
			if !validQueryKey(key, name == "") {
				return &api.RequestError{Reason: "query contains an invalid parameter name"}
			}
			if err := flattenQuery(pairs, queryField(name, key), entries.Value(), depth+1); err != nil {
				return err
			}
		}
		return nil
	case reflect.Array, reflect.Slice:
		for index := range value.Len() {
			if err := flattenQuery(pairs, queryField(name, strconv.Itoa(index)), value.Index(index), depth+1); err != nil {
				return err
			}
		}
		return nil
	default:
		text, err := scalarQuery(value)
		if err != nil {
			return err
		}

		*pairs = append(*pairs, escapeQuery(name)+"="+escapeQuery(text))
		return nil
	}
}

// validQueryKey rejects names PHP would rewrite, split or treat as an implicit index.
func validQueryKey(key string, topLevel bool) bool {
	if !utf8.ValidString(key) || strings.TrimSpace(key) == "" || strings.ContainsAny(key, "[]\x00") {
		return false
	}
	return !topLevel || !strings.ContainsAny(key, ". ")
}

// queryField names a child map entry or explicit array index.
func queryField(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "[" + key + "]"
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
