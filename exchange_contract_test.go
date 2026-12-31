package exchanger_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestExchangeInputBoundaries checks the same route and pricing constraints
// in saved orders, typed drafts and query selectors. A failed check must
// prevent signing or sending any part of the rejected request.
func TestExchangeInputBoundaries(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid exchange input reached the transport")
	})
	tooLong := strings.Repeat("界", 65)
	ctx := t.Context()
	selector := exchanger.Selector{From: tooLong, ToCurrencyID: 9}
	if _, err := client.Catalog.Resolve(ctx, selector); !isInvalid(err) {
		t.Error("overlong source code reached route lookup")
	}
	if _, err := client.Catalog.Capabilities(ctx, selector); !isInvalid(err) {
		t.Error("overlong source code reached capabilities")
	}
	for _, change := range []func(*exchanger.OrderInput){
		func(o *exchanger.OrderInput) {
			o.RouteID = 0
			o.From = "AED"
			o.To = tooLong
		},
		func(o *exchanger.OrderInput) { o.PromoCode = tooLong },
		func(o *exchanger.OrderInput) { o.Country = "ARE" },
		func(o *exchanger.OrderInput) { o.IncomeAccount = strings.Repeat("x", 256) },
		func(o *exchanger.OrderInput) { o.OutcomeAccount = strings.Repeat("x", 256) },
		func(o *exchanger.OrderInput) { o.DeviceType = strings.Repeat("x", 33) },
	} {
		input := sampleOrderInput()
		change(&input)
		if _, err := input.JSON(); !isInvalid(err) {
			t.Error("typed order outside the accepted limits")
		}
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.Exchange.SubmitJSON(ctx, raw, "saved-out-of-bounds"); !isInvalid(err) {
			t.Error("saved order outside the accepted limits")
		}
	}
	for _, fragment := range []string{
		`"checkbox_agreements":null`, `"checkbox_agreements":{"fee":null}`,
		`"country":""`, `"city_id":0`, `"city_id":9223372036854775808`,
	} {
		body := json.RawMessage(`{"route_id":7,"amount":"1",` + fragment + `}`)
		if _, err := client.Exchange.SubmitJSON(ctx, body, "saved-out-of-bounds"); !isInvalid(err) {
			t.Errorf("accepted %s", fragment)
		}
	}
}

// TestExactExchangeLimits retains opaque order bytes at the integer and
// Unicode limits. Explicit nulls, false answers and trailing decimal zeros
// must survive the trip from a saved document to the HTTP request.
func TestExactExchangeLimits(t *testing.T) {
	body := json.RawMessage(`{ "route_id":9223372036854775807,"amount":"000.00000000000000000000000100",` +
		`"country":null,"city_id":null,"checkbox_agreements":{"fee":false},"promo_code":"` + strings.Repeat("界", 64) + `" }`)
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		received, err := io.ReadAll(r.Body)
		if err != nil || !bytes.Equal(body, received) {
			t.Error("saved request changed")
		}
		writeResult(t, w, 201, `{"order":{"id":9223372036854775807,"public_id":"sample",`+sampleOrderTerms+`}}`)
	})
	reply, err := client.Exchange.SubmitJSON(t.Context(), body, "saved-max-order")
	if err != nil || reply.Data.Order.ID != 9223372036854775807 {
		t.Fatalf("large order identifier did not survive: %v", err)
	}
}

// TestExchangeRateFields separates optional prices from missing fee choices.
// A response with an invalid selection must retain the server trace on the
// protocol error so the caller can reconcile it with the original lookup.
func TestExchangeRateFields(t *testing.T) {
	fixtures := resultFixtures(t)
	for _, tc := range []struct{ name, from, to string }{
		{"Exchange.Quote", `"value": "220.4000"`, `"value": null`},
		{"Catalog.Capabilities", `"description": "Choose a rate"`, `"description": null, "modes": []`},
		{"Catalog.Capabilities", `"description": "Choose a rate"`, `"default": "1"`},
		{"Catalog.Capabilities", `"description": "Choose a rate"`, `"selectable": null`},
		{"Catalog.Resolve", `"description": "Route pricing"`, `"description": 42`},
		{"Exchange.Quote", `"selector_fees":`, `"unknown_fees":`},
		{"Exchange.Quote", `"value": "220.4"`, `"value": null`},
		{"Exchange.Quote", `"value": "220.4"`, `"value": "1e8"`},
		{"Exchange.Quote", `"give": "0.50"`, `"give": " " `},
		{"Exchange.Quote", `"receive": "110.200"`, `"receive": "11,00"`},
		{"Exchange.Quote", `"value": "221.0"`, `"value": "0.01USD"`},
		{"Exchange.Quote", `"value": "220.4"`, `"value": 220.4`},
		{"Exchange.Quote", `"value": "220.4"`, `"value": "220.4", "source": "unsupported"`},
		{"Exchange.Quote", `"mode": "single"`, `"mode": "legacy"`},
		{"Exchange.Quote", `"value": "221.0"`, `"available": null`},
		{"Catalog.Capabilities", `"title": null`, `"removed_title": null`},
		{"Catalog.Capabilities", `"description": "Choose a rate"`, `"selectable": true, "modes": {}`},
	} {
		source := string(fixtures[tc.name])
		result := strings.Replace(source, tc.from, tc.to, 1)
		if result == source {
			t.Fatalf("fixture changed for %s", tc.name)
		}
		client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 200, result) })
		var err error
		switch tc.name {
		case "Catalog.Capabilities":
			_, err = client.Catalog.Capabilities(t.Context(), exchanger.Selector{RouteID: 101})
		case "Catalog.Resolve":
			_, err = client.Catalog.Resolve(t.Context(), exchanger.Selector{RouteID: 101})
		case "Exchange.Quote":
			_, err = client.Exchange.Quote(t.Context(), exchanger.QuoteInput{RouteID: 101, Amount: "1"})
		}
		var protocol *exchanger.ProtocolError
		if !errors.As(err, &protocol) || protocol.Meta.RequestID != "contract" {
			t.Errorf("accepted invalid %s or lost request ID: %v", tc.name, err)
		}
	}
}

// TestOptionalRateProjections keeps an absent effective price distinct
// from a decimal string and checks how the capability map distinguishes
// a single published rate from a route that offers both choices.
func TestOptionalRateProjections(t *testing.T) {
	fixtures := resultFixtures(t)
	quote := strings.Replace(string(fixtures["Exchange.Quote"]), `"value": "220.4"`, `"display": "1:220.4"`, 1)
	client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 200, quote) })
	offer, err := client.Exchange.Quote(t.Context(), exchanger.QuoteInput{RouteID: 101, Amount: "0.50"})
	if err != nil {
		t.Fatal(err)
	}
	price := offer.Data.Quote.Rate
	if price.Value != nil || price.Display == nil || *price.Display != "1:220.4" {
		t.Error("omitted rate value was inferred from the localized label")
	}
	for _, tc := range []struct {
		projection string
		count      int
	}{
		{`"description":null`, -1},
		{`"description":null,"selectable":false,"default":"fixed","modes":{}`, 0},
		{`"description":null,"selectable":true,"default":"fixed","modes":{"fixed":{"fee":"+10%","is_displayed":true},"floating":{"fee":null,"is_displayed":false}}`, 2},
	} {
		result := strings.Replace(string(fixtures["Catalog.Capabilities"]), `"description": "Choose a rate"`, tc.projection, 1)
		catalog := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 200, result) })
		matrix, err := catalog.Catalog.Capabilities(t.Context(), exchanger.Selector{RouteID: 101})
		if err != nil {
			t.Fatal(err)
		}
		rate := matrix.Data.Capabilities.Rate
		if rate.Description != nil {
			t.Error("null capability description must remain absent")
		}
		if tc.count < 0 {
			if rate.Selectable != nil || rate.Default != nil || rate.Modes != nil {
				t.Error("inferred omitted rate options")
			}
			continue
		}
		if rate.Selectable == nil || *rate.Selectable != (tc.count > 0) || rate.Default == nil || *rate.Default != "fixed" || rate.Modes == nil || len(rate.Modes) != tc.count {
			t.Error("lost rate choice or default")
		}
		if tc.count == 2 {
			fixed := rate.Modes["fixed"]
			if fixed.Fee == nil || *fixed.Fee != "+10%" || !fixed.IsDisplayed || rate.Modes["floating"].Fee != nil {
				t.Error("fee display or amount changed")
			}
		}
	}
}

// TestSelectedFeeLimit preserves every chosen fee at the native pricing
// limit. Neither a typed draft nor saved bytes may reach the transport
// with more choices than the calculator will apply.
func TestSelectedFeeLimit(t *testing.T) {
	order := sampleOrderInput()
	for id := 1; id <= 128; id++ {
		order.SelectedFees = append(order.SelectedFees, exchanger.FeeChoice{ID: int64(id), Scope: "common"})
	}
	saved, err := order.JSON()
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		actual, readErr := io.ReadAll(r.Body)
		if readErr != nil || !bytes.Equal(actual, saved) {
			t.Error("a selected fee changed in transit")
		}
		writeResult(t, w, 201, `{"order":{"id":42,"public_id":"sample",`+sampleOrderTerms+`}}`)
	})
	if _, err := client.Exchange.SubmitJSON(ctx, saved, "fees-at-limit"); err != nil {
		t.Fatal(err)
	}
	order.SelectedFees = append(order.SelectedFees, exchanger.FeeChoice{ID: 129, Scope: "individual"})
	rejected := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("too many fees reached HTTP") })
	if _, err := order.JSON(); !isInvalid(err) {
		t.Error("encoded an order with 129 fees")
	}
	if _, err := rejected.Exchange.Quote(ctx, order.QuoteInput); !isInvalid(err) {
		t.Error("quoted 129 fees")
	}
	overflow, err := json.Marshal(order)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rejected.Exchange.SubmitJSON(ctx, overflow, "fees-over-limit"); !isInvalid(err) {
		t.Error("replayed 129 fees")
	}
}
