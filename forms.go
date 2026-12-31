package exchanger

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
)

// Dictionary holds a server-defined collection keyed by field, city or
// handler name. The API returns either an object or an empty array for an
// empty collection. A nonempty array has no keys and is rejected.
type Dictionary[T any] map[string]T

// UnmarshalJSON preserves all keys, including numeric-looking strings. An
// explicit empty array produces an allocated empty map.
func (d *Dictionary[T]) UnmarshalJSON(data []byte) error {
	var result map[string]T
	if err := decodeObjectOrEmpty(data, &result); err != nil {
		return err
	}
	*d = result
	return nil
}

// decodeObjectOrEmpty normalizes only the documented empty collection
// representation, rejecting arrays with elements instead of discarding them.
func decodeObjectOrEmpty(raw []byte, target any) error {
	data := bytes.TrimSpace(raw)
	if len(data) >= 2 && data[0] == '[' && data[len(data)-1] == ']' && len(bytes.TrimSpace(data[1:len(data)-1])) == 0 {
		data = []byte("{}")
	}
	if len(data) == 0 || data[0] != '{' {
		return errors.New("expected an object or an empty array")
	}
	return json.Unmarshal(data, target)
}

// ValidationRules describes constraints for one identity field. A missing
// numeric constraint is distinct from an explicit zero in the published form.
type ValidationRules struct {
	Min      *int64   `json:"min"`
	Max      *int64   `json:"max"`
	Regex    *string  `json:"regex"`
	Mimes    []string `json:"mimes"`
	MaxMB    *int64   `json:"max_mb"`
	MaxFiles *int64   `json:"max_files"`
}

// UnmarshalJSON supports fields without constraints. An explicit empty
// rule set clears any constraints from a previous decode.
func (rules *ValidationRules) UnmarshalJSON(raw []byte) error {
	// fields decodes the ValidationRules properties through the standard
	// JSON decoder without invoking this method recursively.
	type fields ValidationRules
	var result fields
	if err := decodeObjectOrEmpty(raw, &result); err != nil {
		return err
	}
	*rules = ValidationRules(result)
	return nil
}

// SubmittedChecks identifies the verification resources created during one
// order submission. Both pointers may be nil if no check was requested.
type SubmittedChecks struct {
	Identity *IdentityVerification `json:"identity"`
	Card     *CardVerification     `json:"card"`
}

// UnmarshalJSON retains independently submitted resources and accepts an
// empty array when the server has no submission details.
func (checks *SubmittedChecks) UnmarshalJSON(raw []byte) error {
	// fields decodes the SubmittedChecks properties through the standard
	// JSON decoder without invoking this method recursively.
	type fields SubmittedChecks
	var result fields
	if err := decodeObjectOrEmpty(raw, &result); err != nil {
		return err
	}
	*checks = SubmittedChecks(result)
	return nil
}

// IsRequired evaluates an unconditional flag or a conditional choice in
// the same field group. Codes are compared exactly, including leading zeros
// and the distinction between absent and explicitly empty form values.
func (field ExchangeDynamicField) IsRequired(values map[string]string) bool {
	if field.Required {
		return true
	}
	condition := field.RequiredWhen
	if condition == nil {
		return false
	}
	value, found := values[condition.Field]
	return found && value == condition.Value
}

// UnmarshalJSON checks field descriptors at every nesting level. A missing
// required flag or choice label must not silently become a zero value.
func (field *ExchangeDynamicField) UnmarshalJSON(raw []byte) error {
	// fields decodes the ExchangeDynamicField properties through the standard
	// JSON decoder without invoking this method recursively.
	type fields ExchangeDynamicField
	var result fields
	var data any
	if json.Unmarshal(raw, &data) != nil || !checkDynamicField(data) {
		return errors.New("invalid dynamic field")
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return err
	}
	*field = ExchangeDynamicField(result)
	return nil
}

// RouteSnapshot exposes the identifiers needed to select the correct form.
// The server's signed object remains opaque. Its original bytes, including
// future fields, are the sole source for subsequent submission.
type RouteSnapshot struct {
	confidential
	RouteID      int64
	Version      string
	FormRevision string
	GeneratedAt  string
	ExpiresAt    string
	raw          json.RawMessage
}

var revisionPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// UnmarshalJSON verifies the signed snapshot's required fields before saving
// an independent copy. A supplied form revision must be a lowercase hex digest.
func (snapshot *RouteSnapshot) UnmarshalJSON(raw []byte) error {
	var fields struct {
		RouteID      int64           `json:"route_id"`
		Version      string          `json:"version"`
		Hash         string          `json:"hash"`
		Proof        string          `json:"expiry_signature"`
		GeneratedAt  string          `json:"generated_at"`
		ExpiresAt    string          `json:"expires_at"`
		FormRevision json.RawMessage `json:"form_revision"`
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if fields.RouteID <= 0 || !present(fields.Version, fields.Hash, fields.Proof, fields.GeneratedAt, fields.ExpiresAt) {
		return errors.New("incomplete route snapshot")
	}
	var revision string
	if fields.FormRevision != nil {
		if json.Unmarshal(fields.FormRevision, &revision) != nil || !revisionPattern.MatchString(revision) {
			return errors.New("invalid form revision")
		}
	}
	*snapshot = RouteSnapshot{
		RouteID:      fields.RouteID,
		Version:      fields.Version,
		FormRevision: revision,
		GeneratedAt:  fields.GeneratedAt,
		ExpiresAt:    fields.ExpiresAt,
		raw:          bytes.Clone(raw),
	}
	return nil
}

// Bytes returns an independent copy of the original snapshot, including
// extension fields and the original spelling of every JSON number.
func (snapshot RouteSnapshot) Bytes() []byte {
	return bytes.Clone(snapshot.raw)
}

// MarshalJSON always reuses the received object. A snapshot cannot be
// fabricated by populating or editing its public projection.
func (snapshot RouteSnapshot) MarshalJSON() ([]byte, error) {
	if snapshot.raw == nil {
		return nil, errors.New("a server-issued snapshot is required")
	}
	return snapshot.Bytes(), nil
}

// OrderReference carries the identifiers of an order linked from a review
// or verification request without implying that the full order was returned.
type OrderReference struct {
	ID         int64       `json:"id"`
	PublicID   ReferenceID `json:"public_id"`
	TrackingID *string     `json:"tracking_id"`
}

// PaymentDetails describes the active checkout link or payment requisites.
// Consult the parent instruction mode before selecting a destination.
type PaymentDetails struct {
	confidential
	CheckoutURL string               `json:"checkout_url"`
	Account     string               `json:"account"`
	Memo        *string              `json:"memo"`
	Bank        *string              `json:"bank"`
	Fields      []PaymentDetailField `json:"fields"`
}

// ReferenceID represents the public identifier in a compact order reference.
// An installation can return a string or an integer in this projection.
// Keep the exact digits even when the value exceeds JavaScript's safe range.
type ReferenceID string

// UnmarshalJSON accepts textual identifiers and unsigned decimal tokens.
// Fractional numbers, null and exponent notation cannot name an order.
func (id *ReferenceID) UnmarshalJSON(raw []byte) error {
	if len(raw) == 0 {
		return errors.New("empty reference identifier")
	}
	if raw[0] == '"' {
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return err
		}
		*id = ReferenceID(value)
		return nil
	}
	for _, digit := range raw {
		if digit < '0' || digit > '9' {
			return errors.New("expected a string or an unsigned integer")
		}
	}
	*id = ReferenceID(raw)
	return nil
}
