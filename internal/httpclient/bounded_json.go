package httpclient

import (
	"encoding"
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// DefaultMaxRequestBytes is the JSON request limit used when Config leaves
// MaxRequestBytes unset. Configurable installations can allow larger bodies.
const DefaultMaxRequestBytes int64 = 4 << 20

const maxRequestNodes int64 = 100_000
const maxRequestDepth = 64
const maxRequestFieldTagBytes int64 = 8 << 10

var jsonRawMessageType = reflect.TypeFor[json.RawMessage]()
var jsonNumberType = reflect.TypeFor[json.Number]()
var jsonMarshalerType = reflect.TypeFor[json.Marshaler]()
var textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()

// MarshalJSONWithLimit bounds caller-owned data before invoking json.Marshal,
// then checks the exact serialized size. It rejects deep, excessively broad,
// or custom-marshaled values and arbitrary structs whose output cannot be
// bounded from JSON-native fields. The SDK's own typed request models,
// FeeSelection, and json.RawMessage have explicit bounded handling.
func MarshalJSONWithLimit(body any, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, &api.RequestError{Reason: "JSON request size limit must be positive"}
	}

	tagWorkLimit := maxBytes
	if tagWorkLimit > math.MaxInt64-maxRequestFieldTagBytes {
		tagWorkLimit = math.MaxInt64
	} else {
		tagWorkLimit += maxRequestFieldTagBytes
	}
	guard := jsonInputGuard{maxBytes: maxBytes, tagWorkLimit: tagWorkLimit}
	if err := guard.visit(reflect.ValueOf(body), 0); err != nil {
		return nil, err
	}

	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, &api.RequestError{Reason: "request body could not be encoded as JSON"}
	}
	if int64(len(encoded)) > maxBytes {
		return nil, &api.RequestError{Reason: "JSON request exceeds the size limit"}
	}
	return encoded, nil
}

// jsonInputGuard bounds a conservative serialized-size lower bound and
// traversal work before the encoder allocates its output. The exact encoded
// size is still checked after serialization because some encodings expand.
type jsonInputGuard struct {
	maxBytes     int64
	dynamicBytes int64
	nodes        int64
	tagWorkBytes int64
	tagWorkLimit int64
}

// addBytes charges bytes that every encoding of the visited value must emit,
// without allowing the running lower bound to overflow.
func (guard *jsonInputGuard) addBytes(size int64) error {
	if size > guard.maxBytes-guard.dynamicBytes {
		return &api.RequestError{Reason: "JSON request exceeds the size limit"}
	}
	guard.dynamicBytes += size
	return nil
}

// visit walks values without copying map keys or collection contents. A depth
// and node budget stops cycles and broad objects before the JSON encoder sorts
// maps or grows its output buffer.
func (guard *jsonInputGuard) visit(value reflect.Value, depth int) error {
	return guard.visitValue(value, depth, false)
}

// visitValue tracks whether an anonymous field is flattened into its parent
// object, so its struct does not receive a second pair of JSON braces.
func (guard *jsonInputGuard) visitValue(value reflect.Value, depth int, inline bool) error {
	if depth > maxRequestDepth || guard.nodes >= maxRequestNodes {
		return &api.RequestError{Reason: "JSON request exceeds the complexity limit"}
	}
	guard.nodes++
	if !value.IsValid() {
		if inline {
			return nil
		}
		return guard.addBytes(4)
	}

	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			if inline {
				return nil
			}
			return guard.addBytes(4)
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Pointer && value.IsNil() {
		if inline {
			return nil
		}
		return guard.addBytes(4)
	}

	if raw, ok := rawJSONValue(value); ok {
		return guard.rawJSON(raw)
	}
	if isSDKFeeSelection(value.Type()) {
		return guard.feeSelection(value, depth)
	}
	if hasCustomJSONEncoding(value) {
		return &api.RequestError{Reason: "request body contains an unsupported JSON marshaler"}
	}
	if value.Type() == jsonNumberType {
		// The standard encoder emits json.Number without string quotes and
		// treats its empty spelling as the single digit zero.
		spelling := value.String()
		if spelling == "" {
			return guard.addBytes(1)
		}
		return guard.addBytes(int64(len(spelling)))
	}

	switch value.Kind() {
	case reflect.Pointer:
		return guard.visitValue(value.Elem(), depth+1, inline)
	case reflect.String:
		return guard.stringValue(value.String())
	case reflect.Map:
		if value.IsNil() {
			return guard.addBytes(4)
		}
		if err := guard.collectionPunctuation(value.Len()); err != nil {
			return err
		}
		iterator := value.MapRange()
		for iterator.Next() {
			if err := guard.mapKey(iterator.Key()); err != nil {
				return err
			}
			if err := guard.visitValue(iterator.Value(), depth+1, false); err != nil {
				return err
			}
		}
		return nil
	case reflect.Slice:
		elementType := value.Type().Elem()
		if elementType.Kind() == reflect.Uint8 &&
			!elementType.Implements(jsonMarshalerType) && !elementType.Implements(textMarshalerType) &&
			!reflect.PointerTo(elementType).Implements(jsonMarshalerType) &&
			!reflect.PointerTo(elementType).Implements(textMarshalerType) {
			if value.IsNil() {
				return guard.addBytes(4)
			}
			if err := guard.addBytes(2); err != nil {
				return err
			}
			length := int64(value.Len())
			groups := length / 3
			if length%3 != 0 {
				groups++
			}
			if groups > guard.maxBytes/4 {
				return &api.RequestError{Reason: "JSON request exceeds the size limit"}
			}
			return guard.addBytes(groups * 4)
		}
		if value.IsNil() {
			return guard.addBytes(4)
		}
		fallthrough
	case reflect.Array:
		if err := guard.collectionPunctuation(value.Len()); err != nil {
			return err
		}
		for index := 0; index < value.Len(); index++ {
			if err := guard.visitValue(value.Index(index), depth+1, false); err != nil {
				return err
			}
		}
		return nil
	case reflect.Struct:
		if !isSDKRequestStruct(value.Type()) {
			return &api.RequestError{Reason: "request body contains an unsupported JSON struct"}
		}
		if !inline {
			if err := guard.addBytes(2); err != nil {
				return err
			}
		}
		var namedFields int
		countFieldPunctuation := value.NumField() <= 64
		for index := 0; index < value.NumField(); index++ {
			field := value.Type().Field(index)
			if field.Anonymous {
				countFieldPunctuation = false
			}
			if field.PkgPath != "" && !field.Anonymous {
				continue
			}
			tagBytes := int64(len(field.Tag))
			if tagBytes > maxRequestFieldTagBytes || tagBytes > guard.tagWorkLimit-guard.tagWorkBytes {
				return &api.RequestError{Reason: "JSON request exceeds the size limit"}
			}
			guard.tagWorkBytes += tagBytes
			tag := field.Tag.Get("json")
			if tag == "-" {
				continue
			}
			tagName, options, _ := strings.Cut(tag, ",")
			if !isValidJSONTag(tagName) {
				tagName = ""
			}
			name := tagName
			if name == "" {
				name = field.Name
			}
			fieldValue := value.Field(index)
			if strings.Contains(","+options+",", ",omitempty,") && isJSONEmptyValue(fieldValue) {
				continue
			}
			if strings.Contains(","+options+",", ",omitzero,") {
				countFieldPunctuation = false
			}
			inlineField := field.Anonymous && tagName == ""
			if !inlineField {
				if err := guard.fieldName(name); err != nil {
					return err
				}
				if !field.Anonymous {
					namedFields++
				}
			}
			if err := guard.visitValue(fieldValue, depth+1, inlineField); err != nil {
				return err
			}
		}
		if countFieldPunctuation && namedFields > 0 && uniqueDirectJSONNames(value.Type()) {
			if err := guard.addBytes(int64(4*namedFields - 1)); err != nil {
				return err
			}
		}
		return nil

	case reflect.Bool:
		if value.Bool() {
			return guard.addBytes(4)
		}
		return guard.addBytes(5)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return guard.addBytes(integerJSONBytes(value.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return guard.addBytes(unsignedJSONBytes(value.Uint()))
	case reflect.Float32, reflect.Float64:
		size, err := floatJSONBytes(value.Float(), value.Type().Bits())
		if err != nil {
			return err
		}
		return guard.addBytes(size)
	default:
		return &api.RequestError{Reason: "request body could not be encoded as JSON"}
	}
}

// isSDKRequestStruct permits the SDK's typed request models while requiring
// caller-supplied dynamic fields to use JSON-native maps, slices, and scalars.
// Arbitrary structs can hide encoder work behind tags and field promotion.
func isSDKRequestStruct(valueType reflect.Type) bool {
	switch valueType.PkgPath() {
	case "github.com/iexexchanger/exchanger-sdk-go/api",
		"github.com/iexexchanger/exchanger-sdk-go/api/account",
		"github.com/iexexchanger/exchanger-sdk-go/api/exchange",
		"github.com/iexexchanger/exchanger-sdk-go/api/partner",
		"github.com/iexexchanger/exchanger-sdk-go/api/platform",
		"github.com/iexexchanger/exchanger-sdk-go/api/verification",
		"github.com/iexexchanger/exchanger-sdk-go/api/webhooks":
		return true
	default:
		return false
	}
}

// collectionPunctuation charges the delimiters and separators every
// non-nil JSON array or map emits, before visiting its individual elements.
func (guard *jsonInputGuard) collectionPunctuation(length int) error {
	if err := guard.addBytes(2); err != nil {
		return err
	}
	if length > 1 {
		return guard.addBytes(int64(length - 1))
	}
	return nil
}

// integerJSONBytes measures a signed decimal number without allocating an
// encoded request or relying on platform-specific integer widths.
func integerJSONBytes(value int64) int64 {
	var digits [32]byte
	return int64(len(strconv.AppendInt(digits[:0], value, 10)))
}

// unsignedJSONBytes measures an unsigned decimal number in the same way.
func unsignedJSONBytes(value uint64) int64 {
	var digits [32]byte
	return int64(len(strconv.AppendUint(digits[:0], value, 10)))
}

// floatJSONBytes measures the finite spelling selected by encoding/json for
// float32 or float64, including its exponent thresholds and short exponents.
// It uses a stack buffer so preflight never builds an aggregate JSON body.
func floatJSONBytes(value float64, bits int) (int64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, &api.RequestError{Reason: "request body could not be encoded as JSON"}
	}

	abs := math.Abs(value)
	format := byte('f')
	if abs != 0 && (bits == 64 && (abs < 1e-6 || abs >= 1e21) ||
		bits == 32 && (float32(abs) < 1e-6 || float32(abs) >= 1e21)) {
		format = 'e'
	}

	var digits [64]byte
	encoded := strconv.AppendFloat(digits[:0], value, format, -1, bits)
	length := len(encoded)
	if format == 'e' && length >= 4 && encoded[length-4] == 'e' &&
		encoded[length-3] == '-' && encoded[length-2] == '0' {
		length--
	}
	return int64(length), nil
}

// fieldName charges the selected JSON name, including fallback to the Go
// identifier for an invalid tag, without charging a discarded alternative.
func (guard *jsonInputGuard) fieldName(name string) error {
	nameBytes, withinLimit := escapedStringBytes(name, guard.maxBytes-guard.dynamicBytes)
	if !withinLimit {
		return &api.RequestError{Reason: "JSON request exceeds the size limit"}
	}
	return guard.addBytes(nameBytes)
}

// uniqueDirectJSONNames checks whether direct exported fields can be counted
// without accidentally charging fields discarded by name conflict resolution.
// Large reflected struct types keep the conservative brace-only bound.
func uniqueDirectJSONNames(valueType reflect.Type) bool {
	for first := 0; first < valueType.NumField(); first++ {
		firstField := valueType.Field(first)
		if firstField.Anonymous || firstField.PkgPath != "" || firstField.Tag.Get("json") == "-" {
			continue
		}
		firstName := directJSONName(firstField)
		for second := first + 1; second < valueType.NumField(); second++ {
			secondField := valueType.Field(second)
			if secondField.Anonymous || secondField.PkgPath != "" || secondField.Tag.Get("json") == "-" {
				continue
			}
			if firstName == directJSONName(secondField) {
				return false
			}
		}
	}
	return true
}

// directJSONName resolves the field name using the same tag validity rule as
// encoding/json, so the budget follows the name that actually appears.
func directJSONName(field reflect.StructField) string {
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if isValidJSONTag(name) {
		return name
	}
	return field.Name
}

// isValidJSONTag follows encoding/json's permitted field-name characters.
// Invalid names fall back to the Go identifier during field selection.
func isValidJSONTag(name string) bool {
	if name == "" {
		return false
	}
	for _, character := range name {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", character):
		case !unicode.IsLetter(character) && !unicode.IsDigit(character):
			return false
		}
	}
	return true
}

// feeSelection follows the SDK's custom JSON representation. Counting its
// internal Go field names would reject a body at its exact encoded limit.
func (guard *jsonInputGuard) feeSelection(value reflect.Value, depth int) error {
	if value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	legacy := value.FieldByName("LegacyObject")
	if !legacy.IsNil() {
		return guard.visit(legacy, depth+1)
	}
	entries := value.FieldByName("Entries")
	if entries.IsNil() {
		return guard.addBytes(2)
	}
	return guard.visit(entries, depth+1)
}

// isJSONEmptyValue follows the standard encoder's omitempty rules so omitted
// optional fields do not consume a preflight budget or block an exact limit.
func isJSONEmptyValue(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr, reflect.Float32, reflect.Float64, reflect.Interface, reflect.Pointer:
		return value.IsZero()
	default:
		return false
	}
}

// mapKey accounts for quoted keys and colons before json.Marshal allocates
// and sorts its complete key list. Numeric key widths are measured exactly.
func (guard *jsonInputGuard) mapKey(key reflect.Value) error {
	if key.Type().Implements(textMarshalerType) {
		return &api.RequestError{Reason: "request body contains an unsupported JSON marshaler"}
	}
	if guard.nodes >= maxRequestNodes {
		return &api.RequestError{Reason: "JSON request exceeds the complexity limit"}
	}
	guard.nodes++
	if key.Kind() == reflect.String {
		if err := guard.stringValue(key.String()); err != nil {
			return err
		}
		return guard.addBytes(1)
	}
	switch key.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return guard.addBytes(3 + integerJSONBytes(key.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return guard.addBytes(3 + unsignedJSONBytes(key.Uint()))
	default:
		return &api.RequestError{Reason: "request body could not be encoded as JSON"}
	}
}

// rawJSON accounts for an embedded raw value and checks its collection budget
// without decoding it into a potentially large intermediate tree.
func (guard *jsonInputGuard) rawJSON(raw []byte) error {
	if raw == nil {
		return guard.addBytes(4)
	}
	if int64(len(raw)) > guard.maxBytes-guard.dynamicBytes {
		return &api.RequestError{Reason: "JSON request exceeds the size limit"}
	}
	if len(raw) > 0 {
		if !json.Valid(raw) {
			return &api.RequestError{Reason: "request body contains invalid raw JSON"}
		}
		tokens, withinLimit := countJSONTokens(raw, maxRequestNodes-guard.nodes)
		if !withinLimit {
			return &api.RequestError{Reason: "JSON request exceeds the complexity limit"}
		}
		guard.nodes += tokens
	}
	for index := 0; index < len(raw); index++ {
		current := raw[index]
		if current == '<' || current == '>' || current == '&' {
			if err := guard.addBytes(6); err != nil {
				return err
			}
			continue
		}
		if current == 0xe2 && index+2 < len(raw) && raw[index+1] == 0x80 &&
			(raw[index+2] == 0xa8 || raw[index+2] == 0xa9) {
			if err := guard.addBytes(6); err != nil {
				return err
			}
			index += 2
			continue
		}
		if err := guard.addBytes(1); err != nil {
			return err
		}
	}
	return nil
}

// stringValue measures a quoted JSON string without constructing an escaped
// copy. Its caller charges any surrounding object punctuation separately.
func (guard *jsonInputGuard) stringValue(value string) error {
	if err := guard.addBytes(2); err != nil {
		return err
	}
	cost, withinLimit := escapedStringBytes(value, guard.maxBytes-guard.dynamicBytes)
	if !withinLimit {
		return &api.RequestError{Reason: "JSON request exceeds the size limit"}
	}
	return guard.addBytes(cost)
}

// escapedStringBytes measures JSON string content without allocating its
// escaped representation. It stops as soon as the byte budget is exceeded.
func escapedStringBytes(value string, limit int64) (int64, bool) {
	if int64(len(value)) > limit {
		return 0, false
	}
	var total int64
	for index := 0; index < len(value); {
		current := value[index]
		if current < utf8.RuneSelf {
			cost := int64(1)
			switch current {
			case '\\', '"', '\b', '\f', '\n', '\r', '\t':
				cost = 2
			case '<', '>', '&':
				cost = 6
			default:
				if current < 0x20 {
					cost = 6
				}
			}
			if cost > limit-total {
				return 0, false
			}
			total += cost
			index++
			continue
		}
		runeValue, size := utf8.DecodeRuneInString(value[index:])
		cost := int64(size)
		if runeValue == utf8.RuneError && size == 1 ||
			runeValue == '\u2028' || runeValue == '\u2029' {
			cost = 6
		}
		if cost > limit-total {
			return 0, false
		}
		total += cost
		index += size
	}
	return total, true
}

// rawJSONValue recognizes both value and pointer forms used by snapshot and
// legacy fee fields. Nil raw values encode as JSON null.
func rawJSONValue(value reflect.Value) ([]byte, bool) {
	if value.Type() == jsonRawMessageType {
		return value.Bytes(), true
	}
	if value.Kind() == reflect.Pointer && value.Type().Elem() == jsonRawMessageType {
		return value.Elem().Bytes(), true
	}
	return nil, false
}

// hasCustomJSONEncoding detects both value and addressable pointer marshalers.
// Unknown implementations can allocate arbitrarily large output from tiny input.
func hasCustomJSONEncoding(value reflect.Value) bool {
	valueType := value.Type()
	if valueType.Implements(jsonMarshalerType) || valueType.Implements(textMarshalerType) {
		return true
	}
	return value.CanAddr() &&
		(value.Addr().Type().Implements(jsonMarshalerType) || value.Addr().Type().Implements(textMarshalerType))
}

// isSDKFeeSelection permits the SDK's sole request-side custom marshaler. Its
// output is either its bounded Entries slice or its bounded LegacyObject bytes.
func isSDKFeeSelection(valueType reflect.Type) bool {
	if valueType.Kind() == reflect.Pointer {
		valueType = valueType.Elem()
	}
	return valueType.PkgPath() == "github.com/iexexchanger/exchanger-sdk-go/api/exchange" &&
		valueType.Name() == "FeeSelection"
}
