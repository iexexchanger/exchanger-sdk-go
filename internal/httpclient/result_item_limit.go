package httpclient

import (
	"bytes"
	"encoding/json"
	"strings"
)

// MaxPageItems is the largest page the API returns for paginated operations.
// The server applies this bound to both page and cursor pagination before it
// serializes the result array.
const MaxPageItems int64 = 100

// withinResultItemLimit counts only the elements of a top-level result array.
// The API envelope has already been decoded, so raw contains valid JSON; its
// metadata and any nested arrays remain governed by the separate wire and
// token budgets. This scan avoids allocating a typed page before its size is
// checked against the server's documented pagination contract.
func withinResultItemLimit(raw []byte, maxItems int64) bool {
	if maxItems <= 0 {
		return true
	}

	depth := 0
	items := int64(0)
	expectsValue := false
	inString := false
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

		if depth == 0 {
			switch current {
			case ' ', '\t', '\r', '\n':
				continue
			case '[':
				depth = 1
				expectsValue = true
				continue
			default:
				// A non-array result is a typed protocol error, not a page-size error.
				return true
			}
		}

		switch current {
		case '"':
			if depth == 1 && expectsValue {
				items++
				expectsValue = false
				if items > maxItems {
					return false
				}
			}
			inString = true
		case '[', '{':
			if depth == 1 && expectsValue {
				items++
				expectsValue = false
				if items > maxItems {
					return false
				}
			}
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				return true
			}
		case ',':
			if depth == 1 {
				expectsValue = true
			}
		case 't', 'f', 'n', '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			if depth == 1 && expectsValue {
				items++
				expectsValue = false
				if items > maxItems {
					return false
				}
			}
		}
	}
	return true
}

// withinResultFieldItemLimit checks every occurrence of a page array field in
// an object-shaped result before typed decoding. Duplicate and differently
// cased JSON keys must all be checked because the typed decoder visits each
// value, even when a later occurrence replaces the final field value.
func withinResultFieldItemLimit(raw []byte, field string, maxItems int64) bool {
	if field == "" || maxItems <= 0 {
		return true
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') {
		// The typed result decoder reports a malformed or unexpected shape.
		return true
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return true
		}
		key, ok := keyToken.(string)
		if !ok {
			return true
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return true
		}
		if strings.EqualFold(key, field) && !withinResultItemLimit(value, maxItems) {
			return false
		}
	}
	return true
}
