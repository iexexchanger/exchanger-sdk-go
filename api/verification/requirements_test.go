package verification

import (
	"encoding/json"
	"testing"
)

// TestVerificationObjectOrEmptyArray checks both documented representations of empty checks.
func TestVerificationObjectOrEmptyArray(t *testing.T) {
	var empty OrderSubmitResult
	if err := json.Unmarshal([]byte(`{"submitted":[ ],"requirements":{"card":{"required":true}}}`), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Submitted.Identity != nil || empty.Submitted.Card != nil || !empty.Requirements.Card.Required {
		t.Fatalf("unexpected empty result: %+v", empty)
	}

	var selected OrderSubmitResult
	payload := `{"submitted":{"identity":{"id":21,"status":{"key":"approved"}}},"requirements":{}}`
	if err := json.Unmarshal([]byte(payload), &selected); err != nil {
		t.Fatal(err)
	}
	if selected.Submitted.Identity == nil || selected.Submitted.Identity.ID != 21 || selected.Submitted.Identity.Status.Key != "approved" {
		t.Fatalf("unexpected submitted identity: %+v", selected.Submitted.Identity)
	}
}

// TestIdentityFieldValidation checks empty rules and a typed nonempty rule set.
func TestIdentityFieldValidation(t *testing.T) {
	var field IdentityField
	if err := json.Unmarshal([]byte(`{"key":"caption","validation":[]}`), &field); err != nil {
		t.Fatal(err)
	}
	if field.Validation.Max != nil {
		t.Fatalf("empty rules reported a maximum: %+v", field.Validation)
	}
	if err := json.Unmarshal([]byte(`{"key":"phone","validation":{"max":25,"regex":"[0-9]+"}}`), &field); err != nil {
		t.Fatal(err)
	}
	if field.Validation.Max == nil || *field.Validation.Max != 25 || field.Validation.Regex == nil || *field.Validation.Regex != "[0-9]+" {
		t.Fatalf("unexpected rules: %+v", field.Validation)
	}
}
