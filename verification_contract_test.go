package exchanger_test

import (
	"net/http"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestUploadIntentLimits checks the server's character limits before
// requesting storage. Multibyte field keys count by code point, while
// the upload size is an explicit number of bytes.
func TestUploadIntentLimits(t *testing.T) {
	results := resultFixtures(t)
	ctx := t.Context()
	rejected := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid intent reached HTTP") })
	for _, change := range []func(*exchanger.UploadInput){
		func(input *exchanger.UploadInput) { input.Purpose = "order" },
		func(input *exchanger.UploadInput) { input.MaxBytes = new(int64(1023)) },
		func(input *exchanger.UploadInput) { input.FieldKey = new(strings.Repeat("界", 129)) },
		func(input *exchanger.UploadInput) { input.ResourceType = new(strings.Repeat("界", 65)) },
		func(input *exchanger.UploadInput) { input.ResourceID = new(strings.Repeat("界", 129)) },
		func(input *exchanger.UploadInput) { input.AllowedExtensions = []string{"png", strings.Repeat("a", 17)} },
	} {
		input := exchanger.UploadInput{Purpose: "identity_verification"}
		change(&input)
		if _, err := rejected.Files.Begin(ctx, input); !isInvalid(err) {
			t.Errorf("invalid intent was accepted: %v", err)
		}
	}
	client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 201, string(results["Files.Begin"])) })
	_, err := client.Files.Begin(ctx, exchanger.UploadInput{
		Purpose: "identity_verification", MaxBytes: new(int64(1024)),
		ResourceType: new(strings.Repeat("界", 64)), ResourceID: new(strings.Repeat("界", 128)),
		FieldKey: new(strings.Repeat("界", 128)), AllowedExtensions: []string{strings.Repeat("a", 16)},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestStandaloneCardContext covers the two sources of order identity.
// A standalone submission needs a binding. An order submission already
// carries its identifier in the path and may omit both body fields.
func TestStandaloneCardContext(t *testing.T) {
	results := resultFixtures(t)
	ctx := t.Context()
	card := exchanger.CardInput{CardNumber: "1234", FileIntent: "70df4c90-2e0c-4f51-bf22-675fb00c6210"}
	rejected := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("invalid card context reached HTTP") })
	if _, err := rejected.Verification.SubmitCard(ctx, card); !isInvalid(err) {
		t.Error("unbound card was accepted")
	}
	zero := card
	zero.CurrencyID = new(int64(0))
	if _, err := rejected.Verification.SubmitCard(ctx, zero); !isInvalid(err) {
		t.Error("zero currency was accepted")
	}
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/cards") {
			writeResult(t, w, 201, string(results["Verification.SubmitCard"]))
			return
		}
		writeResult(t, w, 200, string(results["Verification.Submit"]))
	})
	if _, err := client.Verification.Submit(ctx, "linked-order", exchanger.VerificationInput{Card: &card}); err != nil {
		t.Fatal(err)
	}
	card.Order = new("linked-order")
	if _, err := client.Verification.SubmitCard(ctx, card); err != nil {
		t.Fatal(err)
	}
	card.Order = nil
	card.CurrencyID = new(int64(1))
	if _, err := client.Verification.SubmitCard(ctx, card); err != nil {
		t.Fatal(err)
	}
}

// TestOrderUploadBinding requires an order reference even when the caller
// supplied whitespace around the resource type. Only the test for missing
// text trims these fields. The request retains the original values.
func TestOrderUploadBinding(t *testing.T) {
	reject := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("unbound order upload reached the transport")
	})
	input := exchanger.UploadInput{Purpose: "card_verification", ResourceType: new(" order ")}
	for _, id := range []*string{nil, new(""), new(" \t ")} {
		input.ResourceID = id
		if _, err := reject.Files.Begin(t.Context(), input); !isInvalid(err) {
			t.Fatalf("unbound order upload accepted: %v", err)
		}
	}
	results := resultFixtures(t)
	client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
		value := strings.Replace(string(results["Files.Begin"]), "identity_verification", "card_verification", 1)
		writeResult(t, w, http.StatusCreated, value)
	})
	input.ResourceID = new("00073")
	if _, err := client.Files.Begin(t.Context(), input); err != nil {
		t.Fatal(err)
	}
}
