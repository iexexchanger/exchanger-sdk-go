package exchanger

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// TestTypedInputPreflight exercises each family of variable-sized input.
// Even compactable raw JSON must stay within the pre-encoding work budget.
func TestTypedInputPreflight(t *testing.T) {
	large := strings.Repeat("x", 257)
	padded := json.RawMessage(strings.Repeat(" ", 256) + "{}")
	oversized := []requestInput{
		ConfirmInput{Type: large},
		ReviewInput{Text: large},
		UploadInput{ResourceID: &large},
		QuoteInput{SelectedFees: []FeeChoice{{ID: 1, Scope: large}}},
		QuoteInput{CheckboxAgreements: map[string]bool{large: true}},
		OrderInput{FieldsIn: Fields{"key": padded}},
		OrderInput{Snapshot: &RouteSnapshot{raw: padded}},
		OrderInput{Handover: &Handover{Address: large}},
		PayoutInput{Amount: &large},
		IdentityInput{FileIntentsByField: map[string][]string{"id": {large}}},
		CardInput{AdditionalFileIntents: []string{large}},
		VerificationInput{Card: &CardInput{Name: &large}},
		SubscriptionInput{Events: []string{large}},
		SubscriptionUpdate{URL: large},
		TestEventInput{Payload: padded},
		QuoteInput{PromoCode: "\xff"},
		IdentityInput{Fields: Fields{"\xff": json.RawMessage("null")}},
	}
	for _, input := range oversized {
		if err := checkInputSize(input, 256); err == nil {
			t.Errorf("%T ignored the input budget", input)
		}
	}
}

// TestInputWorkAcrossFields verifies aggregation across maps and slices.
// A valid document exactly at its encoded byte budget must still be usable.
func TestInputWorkAcrossFields(t *testing.T) {
	quote := QuoteInput{RouteID: 1, Amount: "1.01"}
	order := OrderInput{
		QuoteInput: quote,
		FieldsIn:   Fields{"email": json.RawMessage(`"a@example.test"`)},
		FieldsOut:  Fields{"memo": json.RawMessage(`"literal <tag>"`)},
	}
	want, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := order.JSONWithLimit(int64(len(want)))
	if err != nil || !bytes.Equal(want, actual) {
		t.Fatalf("exact limit failed: %v", err)
	}
	if _, err := order.JSONWithLimit(int64(len(want) - 1)); err == nil {
		t.Error("oversized document accepted")
	}
	if err := checkInputSize(order, 28); err == nil {
		t.Error("map values did not share the same budget")
	}
	quote.SelectedFees = make([]FeeChoice, 10_001)
	if err := checkInputSize(quote, DefaultMaxRequestBytes); err == nil {
		t.Error("oversized collection accepted")
	}
	if _, err := encodeInput(TestEventInput{Payload: json.RawMessage(strings.Repeat(" ", 512) + "{}")}, 256); err == nil {
		t.Error("raw input limit bypassed by JSON compaction")
	}
}
