package exchanger_test

import (
	"encoding/json"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestDynamicChoiceRequiresExactValue distinguishes a string-valued choice
// from its numeric spelling, including the absence of a controlling field.
func TestDynamicChoiceRequiresExactValue(t *testing.T) {
	const body = `{"key":"district","type":"select","required":false,
        "required_when":{"field":"city","value":"007"},
        "options":[{"value":"001","label":"First district"}]}`
	var field exchanger.ExchangeDynamicField
	if err := json.Unmarshal([]byte(body), &field); err != nil {
		t.Fatal(err)
	}
	if len(field.Options) != 1 || field.Options[0].Value != "001" || field.Options[0].Label != "First district" {
		t.Fatal("the SDK must distinguish submitted codes from display labels")
	}
	if !field.IsRequired(map[string]string{"city": "007"}) || field.IsRequired(map[string]string{"city": "7"}) {
		t.Fatal("conditional fields must compare complete choice strings")
	}
	field.RequiredWhen.Value = ""
	if field.IsRequired(nil) || !field.IsRequired(map[string]string{"city": ""}) {
		t.Fatal("a missing choice is different from an explicit empty value")
	}
	field.Required = true
	if !field.IsRequired(nil) {
		t.Fatal("an unconditional requirement always applies")
	}
}

// TestDynamicFieldsRejectIncompleteChoices ensures missing labels, malformed
// controlling rules and null settings never become valid zero-value choices.
func TestDynamicFieldsRejectIncompleteChoices(t *testing.T) {
	for _, field := range []string{
		`{"type":"text","required":false}`,
		`{"key":"region","type":"text"}`,
		`{"key":"region","type":"text","required":null}`,
		`{"key":"region","type":"text","required":false,"required_when":null}`,
		`{"key":"region","type":"text","required":false,"required_when":{"field":"city"}}`,
		`{"key":"region","type":"text","required":false,"required_when":{"field":"city","value":1}}`,
		`{"key":"region","type":"select","required":false,"options":null}`,
		`{"key":"region","type":"select","required":false,"options":[{"value":"00"}]}`,
		`{"key":"region","type":"select","required":false,"options":[{"value":null,"label":"Town"}]}`,
	} {
		var model exchanger.ExchangeDynamicField
		if err := json.Unmarshal([]byte(field), &model); err == nil {
			t.Errorf("accepted incomplete field %s", field)
		}
	}
}

// TestSnapshotValidation distinguishes an absent revision from malformed
// digests and verifies that the exposed byte slice is an independent copy.
func TestSnapshotValidation(t *testing.T) {
	const fields = `"version":"v1","route_id":7,"hash":"hash","expiry_signature":"proof","generated_at":"start","expires_at":"end"`
	valid := strings.Repeat("0a", 32)
	for _, revision := range []string{"", `"` + valid + `"`, `"` + strings.ToUpper(valid) + `"`, "null", `""`, "123", `"bad"`} {
		body := "{" + fields
		if revision != "" {
			body += `,"form_revision":` + revision
		}
		body += "}"
		var snapshot exchanger.RouteSnapshot
		err := json.Unmarshal([]byte(body), &snapshot)
		if revision != "" && revision != `"`+valid+`"` {
			if err == nil {
				t.Fatalf("invalid revision %s accepted", revision)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		snapshot.Bytes()[0] = '.'
		if string(snapshot.Bytes()) != body || (revision != "" && snapshot.FormRevision != valid) {
			t.Fatal("snapshot changed")
		}
	}
}

// TestVerificationObjectOrEmptyArray decodes both an empty submission and a
// selected identity. The accompanying verification requirements remain
// available.
func TestVerificationObjectOrEmptyArray(t *testing.T) {
	var empty exchanger.VerificationReceipt
	if err := json.Unmarshal([]byte(`{"submitted":[ ],"requirements":{"card":{"required":true}}}`), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Submitted.Identity != nil || empty.Submitted.Card != nil || !empty.Requirements.Card.Required {
		t.Fatalf("unexpected empty result: %+v", empty)
	}

	var selected exchanger.VerificationReceipt
	payload := `{"submitted":{"identity":{"id":21,"uuid":"sdk-fixture","source":"manual_kyc","purpose":"identity","status":{"key":"approved"}}},"requirements":{}}`
	if err := json.Unmarshal([]byte(payload), &selected); err != nil {
		t.Fatal(err)
	}
	if selected.Submitted.Identity == nil || selected.Submitted.Identity.ID != 21 || selected.Submitted.Identity.Status.Key != "approved" {
		t.Fatalf("unexpected submitted identity: %+v", selected.Submitted.Identity)
	}
}

// TestIdentityFieldValidation distinguishes an empty rule set from an explicit
// maximum and regular expression supplied by the installation.
func TestIdentityFieldValidation(t *testing.T) {
	var field exchanger.IdentityVerificationField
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

// TestReferenceIDPreservesDigits covers both representations of public_id in a
// compact order projection. Reject numeric spellings that could be silently
// rounded, including an exponent or a fractional number.
func TestReferenceIDPreservesDigits(t *testing.T) {
	for token, want := range map[string]string{
		"9007199254740993": "9007199254740993",
		`"00000134"`:       "00000134",
		`"SB-42"`:          "SB-42",
	} {
		var order exchanger.OrderReference
		body := []byte(`{"public_id":` + token + `}`)
		if err := json.Unmarshal(body, &order); err != nil || string(order.PublicID) != want {
			t.Fatalf("identifier %s changed", token)
		}
	}
	for _, token := range []string{"1.23", "1e8", "-101", "null", "true"} {
		var id exchanger.ReferenceID
		if err := json.Unmarshal([]byte(token), &id); err == nil {
			t.Fatalf("invalid identifier %s accepted", token)
		}
	}
}
