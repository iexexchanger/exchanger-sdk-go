package api

// Query holds endpoint parameters. Nested maps and slices are encoded with
// indexed bracket notation. A nil value is omitted and an empty string is sent.
type Query map[string]any

// RequestOptions allows a single call to select its locale and trace identity.
// A write can also carry a caller-owned idempotency key that is reused on recovery.
type RequestOptions struct {
	// Locale overrides the client locale with at most 64 ASCII bytes of
	// alphanumeric subtags separated by single hyphens or underscores.
	Locale         string
	CorrelationID  string
	IdempotencyKey string
}

// ResolveOptions returns the last supplied option. An empty list uses defaults.
func ResolveOptions(options ...RequestOptions) RequestOptions {
	if len(options) == 0 {
		return RequestOptions{}
	}
	return options[len(options)-1]
}

// Upload holds one file for a multipart operation. Filename is a base name and
// ContentType defaults to application/octet-stream. Content must remain unchanged
// until the operation returns. Replays must reuse the same bytes, name, and type.
type Upload struct {
	Filename    string
	ContentType string
	Content     []byte
}

// Decimal is a string-valued amount, price, or rate on the JSON wire.
// Leaving the value as text preserves its precision and trailing zeroes.
type Decimal string
