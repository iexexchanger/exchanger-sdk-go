package exchanger

import "unicode/utf8"

// inputBudget limits work on the typed, caller-owned request before
// validation or JSON encoding can copy large strings, maps or raw fragments.
// Each visit shares the same allowance, including nested verification inputs.
type inputBudget struct {
	remaining int64
}

// checkInputSize checks variable-sized values in the SDK's closed set of
// request types. It returns a ValidationError for malformed text, oversized
// input or an unknown type. The final document still goes through validateJSON
// because escaping, optional fields and JSON punctuation change its size.
func checkInputSize(input requestInput, maxBytes int64) error {
	budget := inputBudget{remaining: maxBytes}
	if maxBytes < 1 || !budget.accepts(input) {
		return validationError("request values exceed input limits or contain invalid UTF-8")
	}
	return nil
}

// consume charges a nonnegative byte length before any scan or conversion.
// Collection elements also cost at least one byte of syntax, which keeps a
// large number of empty values from evading small request budgets.
func (b *inputBudget) consume(size int) bool {
	if int64(size) > b.remaining {
		return false
	}
	b.remaining -= int64(size)
	return true
}

// text validates original strings before the standard encoder can silently
// substitute replacement characters for invalid UTF-8 in identifiers or keys.
func (b *inputBudget) text(values ...string) bool {
	for _, value := range values {
		if !b.consume(len(value)) || !utf8.ValidString(value) {
			return false
		}
	}
	return true
}

// optionalText counts only supplied pointers. Domain validation separately
// decides whether a missing or explicitly empty value is permitted.
func (b *inputBudget) optionalText(values ...*string) bool {
	for _, value := range values {
		if value != nil && !b.text(*value) {
			return false
		}
	}
	return true
}

// list rejects an oversized string collection before traversing it. The
// element limit matches the maximum accepted by the final JSON validator.
func (b *inputBudget) list(values []string) bool {
	return len(values) <= maxInputArrayItems && b.consume(len(values)) && b.text(values...)
}

// fields accounts for installation-defined keys and their raw JSON values
// without parsing, sorting or copying the map. The raw byte length includes
// whitespace that an encoder might later discard.
func (b *inputBudget) fields(groups ...Fields) bool {
	for _, group := range groups {
		if len(group) > maxInputTokens/2 || !b.consume(len(group)) {
			return false
		}
		for key, raw := range group {
			if !b.text(key) || !b.consume(len(raw)) || !utf8.Valid(raw) {
				return false
			}
		}
	}
	return true
}

// accepts follows the typed request structure without invoking marshalers.
// Fixed-width numeric and boolean fields are bounded by the models themselves.
// The snapshot is charged once for its exact wire bytes, including extensions.
func (b *inputBudget) accepts(input requestInput) bool {
	switch value := input.(type) {
	case QuoteInput:
		if len(value.SelectedFees) > maxInputArrayItems || !b.consume(len(value.SelectedFees)) ||
			len(value.CheckboxAgreements) > maxInputTokens/2 || !b.consume(len(value.CheckboxAgreements)) {
			return false
		}
		for _, fee := range value.SelectedFees {
			if !b.text(fee.Scope) {
				return false
			}
		}
		for key := range value.CheckboxAgreements {
			if !b.text(key) {
				return false
			}
		}
		return b.text(value.From, value.To, value.FromCode, value.ToCode, value.Amount, value.TypeRate, value.PromoCode)
	case OrderInput:
		if value.Snapshot != nil && !b.consume(len(value.Snapshot.raw)) {
			return false
		}
		if value.Handover != nil && !b.text(value.Handover.Method, value.Handover.Address) {
			return false
		}
		return b.accepts(value.QuoteInput) &&
			b.text(value.Country, value.OutcomeAmount, value.IncomeAccount, value.OutcomeAccount, value.DeviceType) &&
			b.fields(value.FieldsIn, value.FieldsOut, value.DirectionFields, value.UserFields, value.ExtraOut)
	case PayoutInput:
		return b.text(value.Wallet) && b.optionalText(value.Amount)
	case ConfirmInput:
		return b.text(value.Type)
	case ReviewInput:
		return b.text(value.Name, value.Text, value.OrderID, value.TrackingID)
	case UploadInput:
		return b.text(value.Purpose) && b.optionalText(value.ResourceType, value.ResourceID, value.FieldKey) &&
			b.list(value.AllowedExtensions)
	case IdentityInput:
		if len(value.FileIntentsByField) > maxInputTokens/2 || !b.consume(len(value.FileIntentsByField)) {
			return false
		}
		for field, intents := range value.FileIntentsByField {
			if !b.text(field) || !b.list(intents) {
				return false
			}
		}
		return b.fields(value.Fields)
	case CardInput:
		return b.optionalText(value.Order, value.Name) && b.text(value.CardNumber, value.FileIntent) &&
			b.list(value.AdditionalFileIntents)
	case VerificationInput:
		return (value.Identity == nil || b.accepts(*value.Identity)) && (value.Card == nil || b.accepts(*value.Card))
	case SubscriptionInput:
		return b.text(value.Name, value.URL, value.PayloadVersion) && b.list(value.Events)
	case SubscriptionUpdate:
		return b.text(value.Name, value.URL, value.Status, value.PayloadVersion) && b.list(value.Events)
	case TestEventInput:
		return b.optionalText(value.EndpointID) && b.text(value.EventType) &&
			b.consume(len(value.Payload)) && utf8.Valid(value.Payload)
	default:
		return false
	}
}
