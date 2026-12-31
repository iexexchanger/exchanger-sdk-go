package exchanger_test

import (
	"encoding/json"
	"net/http"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestCatalogOperationContract checks both signed lookups with the same
// selector. Sending only the chosen fields prevents an implicit default
// from competing with the customer's route or currency pair.
func TestCatalogOperationContract(t *testing.T) {
	results := resultFixtures(t)
	for _, test := range []struct {
		selection exchanger.Selector
		query     string
	}{
		{exchanger.Selector{RouteID: 101}, "route_id=101"},
		{exchanger.Selector{FromCurrencyID: 5, ToCurrencyID: 7}, "from_currency_id=5&to_currency_id=7"},
		{exchanger.Selector{From: "USD", To: "BTC"}, "from=USD&to=BTC"},
		{exchanger.Selector{FromCurrencyID: 5, To: "BTC"}, "from_currency_id=5&to=BTC"},
		{exchanger.Selector{From: "USD", ToCurrencyID: 7}, "from=USD&to_currency_id=7"},
	} {
		client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.RawQuery != test.query {
				t.Errorf("expected a GET with query %q", test.query)
			}
			switch r.URL.Path {
			case "/api/v3/private/exchange/routes/details":
				writeResult(t, w, http.StatusOK, string(results["Catalog.Resolve"]))
			case "/api/v3/private/exchange/routes/capabilities":
				writeResult(t, w, http.StatusOK, string(results["Catalog.Capabilities"]))
			default:
				t.Error("unexpected route lookup path")
			}
		})
		reply, err := client.Catalog.Resolve(t.Context(), test.selection)
		if err != nil {
			t.Fatal(err)
		}
		matrix, err := client.Catalog.Capabilities(t.Context(), test.selection)
		if err != nil {
			t.Fatal(err)
		}
		var data exchanger.OperationContract = reply.Data
		if data.Route.ID != matrix.Data.Capabilities.RouteID {
			t.Fatal("capabilities describe a different route")
		}
		if data.Version != "operation-v5" || data.Route.ID != 101 || data.Snapshot.RouteID != data.Route.ID {
			t.Fatal("catalog lookup lost the route or the version of its contract")
		}
		rules := data.Contract
		if rules.Rate.Description == nil || *rules.Rate.Description != "Route pricing" {
			t.Fatal("missing rate description from the resolved operation")
		}
		if rules.QuoteEndpoint == "" || rules.PreflightEndpoint == "" || rules.OrderEndpoint == "" ||
			rules.AmountSide != "give" || len(rules.CurrencyFields) != 2 {
			t.Fatal("catalog lookup lost an endpoint or amount rule")
		}
		fields := rules.DynamicFields.UserFields
		if len(fields) != 1 || fields[0].Key != "email" || !rules.Files.ReceiptsAllowed || rules.Rate.SelectorFees.Mode != "single" {
			t.Fatal("catalog lookup lost an input, upload or fee rule")
		}
	}
}

// TestRateChoices follows a fixed rate from route discovery to the quote.
// Keep nullable fees, display flags and the two price maps distinct so a
// checkout can show the effective price alongside the original base rate.
func TestRateChoices(t *testing.T) {
	results := resultFixtures(t)
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		var name string
		switch r.URL.Path {
		case "/api/v3/private/exchange/routes/101":
			name = "Catalog.Route"
		case "/api/v3/private/exchange/routes/capabilities":
			if r.URL.RawQuery != "route_id=101" {
				t.Error("missing route selection in the capabilities query")
			}
			name = "Catalog.Capabilities"
		case "/api/v3/private/exchange/quotes":
			name = "Exchange.Quote"
			var body struct {
				TypeRate string `json:"type_rate"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.TypeRate != "fixed" {
				t.Error("quote request lost the customer's rate selection")
			}
		default:
			t.Error("unexpected catalog operation")
			return
		}
		writeResult(t, w, http.StatusOK, string(results[name]))
	})
	route, err := client.Catalog.Route(t.Context(), 101)
	if err != nil {
		t.Fatal(err)
	}
	rate := route.Data.Rate
	fixed, floating := rate.Modes["fixed"], rate.Modes["floating"]
	if !rate.Selectable || rate.Default != "floating" || rate.Course == nil || *rate.Course != "220.4" ||
		fixed.Fee == nil || *fixed.Fee != "+10%" || !fixed.IsDisplayed || floating.Fee != nil || floating.IsDisplayed {
		t.Fatal("route rate lost a fee, display flag or default")
	}

	matrix, err := client.Catalog.Capabilities(t.Context(), exchanger.Selector{RouteID: route.Data.ID})
	if err != nil {
		t.Fatal(err)
	}
	options := matrix.Data.Capabilities.Rate
	if options.Description == nil || *options.Description != "Choose a rate" || options.SelectorFees.Mode != "single" {
		t.Fatal("capabilities lost the rate description or fee options")
	}

	input := exchanger.QuoteInput{RouteID: route.Data.ID, Amount: "0.50", TypeRate: "fixed"}
	offer, err := client.Exchange.Quote(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	quote := offer.Data.Quote
	if quote.Rate.Selected == nil || *quote.Rate.Selected != input.TypeRate || quote.BaseRate.Selected != nil ||
		quote.Rate.Modes["fixed"].Value != "220.4000" || quote.BaseRate.Modes["floating"].Display != "1:223" {
		t.Fatal("quote lost the selected mode or changed a price")
	}
}
