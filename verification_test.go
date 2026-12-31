package exchanger_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestIdentityPublicReferences keeps account verification references distinct
// from upload UUIDs and numeric database IDs. Card checks may still use an
// order's numeric public reference, so their lookup rules remain independent.
func TestIdentityPublicReferences(t *testing.T) {
	reject := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("a numeric identity reference reached the HTTP transport")
	})
	for _, reference := range []string{"42", "00042", " 42 ", "0"} {
		_, identity := reject.Verification.Identity(t.Context(), reference)
		_, actions := reject.Verification.IdentityActions(t.Context(), reference)
		if !isInvalid(identity) || !isInvalid(actions) {
			t.Fatal("identity lookups require the public submission reference")
		}
	}
	results := resultFixtures(t)
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeResult(t, w, http.StatusOK, string(results["Verification.Card"]))
	})
	if _, err := client.Verification.Card(t.Context(), "42"); err != nil {
		t.Fatal(err)
	}
}

// TestVerificationEvidenceLimits covers the largest documented groups and
// rejects reuse across fields and photos even when UUID casing changes.
// Direct and order-linked submissions share the same local input checks.
func TestVerificationEvidenceLimits(t *testing.T) {
	ctx := t.Context()
	reject := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid document grouping reached the HTTP transport")
	})
	var ids []string
	for index := range 11 {
		ids = append(ids, fmt.Sprintf("70df4c90-2e0c-4f51-bf22-%012x", index))
	}
	fields := make(exchanger.Fields)
	groups := make(map[string][]string)
	for index := range 81 {
		key := fmt.Sprintf("field_%d", index)
		fields[key] = json.RawMessage(`"sample"`)
		if index < 31 {
			groups[key] = []string{}
		}
	}
	for _, identity := range []exchanger.IdentityInput{
		{},
		{Fields: exchanger.Fields{}, FileIntentsByField: map[string][]string{}},
		{Fields: fields},
		{FileIntentsByField: groups},
		{FileIntentsByField: map[string][]string{"photos": ids}},
		{FileIntentsByField: map[string][]string{"photos": {ids[0], strings.ToUpper(ids[0])}}},
		{FileIntentsByField: map[string][]string{"first": {ids[0]}, "second": {strings.ToUpper(ids[0])}}},
	} {
		if _, err := reject.Verification.SubmitIdentity(ctx, identity); !isInvalid(err) {
			t.Fatal("invalid identity evidence was accepted")
		}
	}
	for _, additional := range [][]string{ids[1:7], {strings.ToUpper(ids[0])}, {ids[1], strings.ToUpper(ids[1])}} {
		card := exchanger.CardInput{CardNumber: "1234", FileIntent: ids[0], AdditionalFileIntents: additional}
		if _, err := reject.Verification.Submit(ctx, "order", exchanger.VerificationInput{Card: &card}); !isInvalid(err) {
			t.Fatal("invalid additional evidence was accepted")
		}
	}
	delete(fields, "field_80")
	delete(groups, "field_30")
	groups["field_0"] = ids[:10]
	results := resultFixtures(t)
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/identity") {
			writeResult(t, w, http.StatusCreated, string(results["Verification.SubmitIdentity"]))
			return
		}
		writeResult(t, w, http.StatusCreated, string(results["Verification.SubmitCard"]))
	})
	identity := exchanger.IdentityInput{Fields: fields, FileIntentsByField: groups}
	if _, err := client.Verification.SubmitIdentity(ctx, identity); err != nil {
		t.Fatal(err)
	}
	card := exchanger.CardInput{Order: new("linked-order"), CardNumber: "1234", FileIntent: ids[0], AdditionalFileIntents: ids[1:6]}
	if _, err := client.Verification.SubmitCard(ctx, card); err != nil {
		t.Fatal(err)
	}
}

// TestVerificationUploadReferences checks each file identifier in both
// standalone submissions and order-linked requests. An invalid additional
// reference must fail before the server can consume the primary evidence.
func TestVerificationUploadReferences(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid file reference reached the HTTP transport")
	})
	const valid = "70df4c90-2e0c-4f51-bf22-675fb00c6210"
	ctx := t.Context()
	for _, reference := range []string{"00016", "not-a-slot", ""} {
		identity := exchanger.IdentityInput{FileIntentsByField: map[string][]string{"documents": {valid, reference}}}
		_, direct := client.Verification.SubmitIdentity(ctx, identity)
		_, linked := client.Verification.Submit(ctx, "order", exchanger.VerificationInput{Identity: &identity})
		if !isInvalid(direct) || !isInvalid(linked) {
			t.Fatal("identity accepted a document without an upload UUID")
		}
		for _, card := range []exchanger.CardInput{
			{Order: new("order"), CardNumber: "1234", FileIntent: reference},
			{Order: new("order"), CardNumber: "1234", FileIntent: valid, AdditionalFileIntents: []string{reference}},
		} {
			_, direct = client.Verification.SubmitCard(ctx, card)
			_, linked = client.Verification.Submit(ctx, "order", exchanger.VerificationInput{Card: &card})
			if !isInvalid(direct) || !isInvalid(linked) {
				t.Fatal("card submission accepted a photo without an upload UUID")
			}
		}
	}
}
