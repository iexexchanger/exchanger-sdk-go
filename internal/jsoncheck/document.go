// Package jsoncheck validates a bounded document before decoding it into
// application models. It never converts number tokens to floating point.
package jsoncheck

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf8"
)

// Object requires exactly one UTF-8 JSON object with distinct member names
// at every level. Keys, collections and scalar values cost one token each.
func Object(data []byte, maxTokens, maxArrayItems int) bool {
	return ObjectWithFields(data, maxTokens, maxArrayItems, nil)
}

// ObjectWithFields additionally checks each decoded top-level name during the
// bounded token pass. A nil predicate allows arbitrary names. Nested objects
// keep their own contracts, including application-defined form fields.
func ObjectWithFields(data []byte, maxTokens, maxArrayItems int, allowed func(string) bool) bool {
	if !utf8.Valid(data) {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') || maxTokens < 1 {
		return false
	}
	check := budget{decoder: decoder, remaining: maxTokens - 1, maxItems: maxArrayItems, allowed: allowed}
	if !check.collection('{', 1) {
		return false
	}
	_, err = decoder.Token()
	return err == io.EOF
}

// budget tracks the remaining work for one document. The array limit applies
// separately to each collection, including nested arrays of unrelated fields.
type budget struct {
	decoder   *json.Decoder
	remaining int
	maxItems  int
	allowed   func(string) bool
}

// collection consumes everything through the closing delimiter. Controlling
// depth here also limits stack use when the typed decoder later runs.
func (b *budget) collection(open json.Delim, depth int) bool {
	if depth > 96 {
		return false
	}
	var names map[string]struct{}
	if open == '{' {
		names = make(map[string]struct{})
	}
	for index := 0; b.decoder.More(); index++ {
		if b.remaining < 1 {
			return false
		}
		if open == '{' {
			b.remaining--
			token, err := b.decoder.Token()
			name, ok := token.(string)
			if err != nil || !ok || b.remaining < 1 {
				return false
			}
			if _, seen := names[name]; seen {
				return false
			}
			if depth == 1 && b.allowed != nil && !b.allowed(name) {
				return false
			}
			names[name] = struct{}{}
		} else if index >= b.maxItems {
			return false
		}
		b.remaining--
		value, err := b.decoder.Token()
		if err != nil {
			return false
		}
		if nested, ok := value.(json.Delim); ok && !b.collection(nested, depth+1) {
			return false
		}
	}
	// Token itself checks that the two delimiters match.
	_, err := b.decoder.Token()
	return err == nil
}
