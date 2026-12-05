package httpclient

// responseArrayFrame tracks one JSON container during a bounded scan of the
// wire response. Object frames keep commas in objects out of array counts.
type responseArrayFrame struct {
	array      bool
	needsValue bool
	items      int64
}

const defaultMaxResponseArrayItems int64 = 10_000
const maxResponseArrayDepth = 10_000

// withinJSONResponseArrayLimit counts elements in every JSON array before
// unmarshaling either the envelope or a typed result. It does not construct a
// decoded tree, and each array has its own limit. JSON syntax is checked later
// by the decoder, so malformed input below the limit keeps its existing error.
func withinJSONResponseArrayLimit(raw []byte, maxArrayItems int64) bool {
	if maxArrayItems <= 0 {
		return false
	}

	stack := make([]responseArrayFrame, 0, 16)
	inString := false
	inNumber := false
	escaped := false

	countValue := func() bool {
		if len(stack) == 0 {
			return true
		}
		current := &stack[len(stack)-1]
		if !current.array || !current.needsValue {
			return true
		}
		if current.items >= maxArrayItems {
			return false
		}
		current.items++
		current.needsValue = false
		return true
	}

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
		if inNumber {
			switch current {
			case ',', ']', '}', ' ', '\t', '\r', '\n':
				inNumber = false
			default:
				continue
			}
		}

		switch current {
		case '"':
			if !countValue() {
				return false
			}
			inString = true
		case '{', '[':
			if !countValue() || len(stack) >= maxResponseArrayDepth {
				return false
			}
			stack = append(stack, responseArrayFrame{
				array:      current == '[',
				needsValue: current == '[',
			})
		case '}', ']':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case ',':
			if len(stack) > 0 && stack[len(stack)-1].array {
				stack[len(stack)-1].needsValue = true
			}
		case 't', 'f', 'n':
			if !countValue() {
				return false
			}
		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			if !countValue() {
				return false
			}
			inNumber = true
		}
	}
	return true
}
