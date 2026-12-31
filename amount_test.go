package exchanger_test

import (
	"bytes"
	"errors"
	"net/http"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestExchangeAmountsFailLocally requires the same decimal grammar for quote
// requests, creation, preflight, sandbox simulation and durable order bytes.
func TestExchangeAmountsFailLocally(t *testing.T) {
	client := fixtureClient(t, func(writer http.ResponseWriter, request *http.Request) {
		t.Error("invalid decimal reached the HTTP transport")
		writer.WriteHeader(http.StatusBadRequest)
	})
	orderService := client.Exchange
	quoteService := client.Exchange
	ctx := t.Context()
	amountError := func(err error) {
		t.Helper()
		if _, ok := errors.AsType[*exchanger.ValidationError](err); !ok {
			t.Fatalf("expected local amount error, got %T", err)
		}
	}
	for _, amount := range []string{"", "0", "0.000", "-1", "+1", "1.", "1e2", ".3", " 1", "01,10", "0.1\n"} {
		pricing := exchanger.QuoteInput{RouteID: 7, Amount: amount}
		_, err := quoteService.Quote(ctx, pricing)
		amountError(err)
		input := exchanger.OrderInput{QuoteInput: pricing}
		_, err = input.JSON()
		amountError(err)
		_, err = orderService.Preflight(ctx, input)
		amountError(err)
		_, err = orderService.Simulate(ctx, input)
		amountError(err)
		_, err = orderService.Submit(ctx, input, "test-amount-key")
		amountError(err)
	}
	pricing := exchanger.QuoteInput{RouteID: 7, Amount: "1.200"}
	for _, input := range []exchanger.OrderInput{
		{QuoteInput: pricing, OutcomeAmount: "0.0"},
		{QuoteInput: pricing, OutcomeAmount: "1e8"},
	} {
		_, err := input.JSON()
		amountError(err)
	}
}

// TestAmountScaleSurvivesSerialization guards against precision loss and
// accidental canonicalization of caller-owned decimal amounts during replay.
func TestAmountScaleSurvivesSerialization(t *testing.T) {
	expected := []byte(`{"route_id":7,"amount":"000.00000000000000000002100","outcome_amount":"12.0300"}`)
	input := exchanger.OrderInput{
		QuoteInput:    exchanger.QuoteInput{RouteID: 7, Amount: "000.00000000000000000002100"},
		OutcomeAmount: "12.0300",
	}
	body, err := input.JSON()
	if err != nil || !bytes.Equal(body, expected) {
		t.Fatalf("order encoding %s, error %v", body, err)
	}
}

// TestExchangeRouteSelection requires a route identifier or both sides of
// an exchange. Codes and numeric IDs can be mixed across the pair.
func TestExchangeRouteSelection(t *testing.T) {
	for _, pricing := range []exchanger.QuoteInput{
		{},
		{RouteID: -1},
		{RouteID: 7, FromCurrencyID: -1},
		{RouteID: 7, From: "USD", To: "BTC"},
		{RouteID: 7, ToCurrencyID: 5},
		{From: "USD", FromCurrencyID: 1, To: "BTC"},
		{From: "USD", ToCurrencyID: 5, To: "BTC"},
		{From: " ", FromCurrencyID: 1, To: "BTC"},
		{RouteID: 7, SelectedFees: []exchanger.FeeChoice{{ID: 9, Scope: "route"}}},
		{FromCurrencyID: 7},
		{To: "BTC"},
		{From: " ", ToCurrencyID: 7},
	} {
		pricing.Amount = "1.25"
		input := exchanger.OrderInput{QuoteInput: pricing}
		_, err := input.JSON()
		if _, ok := errors.AsType[*exchanger.ValidationError](err); !ok {
			t.Errorf("expected an invalid route or fee selector to fail before serialization, got %T", err)
		}
	}

	for _, pricing := range []exchanger.QuoteInput{
		{RouteID: 7},
		{RouteID: 7, SelectedFees: []exchanger.FeeChoice{
			{ID: 1}, {ID: 2, Scope: "common"}, {ID: 3, Scope: "individual"},
		}},
		{From: "USD", To: "BTC"},
		{From: "BTC", ToCurrencyID: 7},
		{FromCurrencyID: 7, To: "BTC"},
		{FromCurrencyID: 7, ToCurrencyID: 9},
	} {
		pricing.Amount = "1.25"
		input := exchanger.OrderInput{QuoteInput: pricing}
		if _, err := input.JSON(); err != nil {
			t.Fatalf("valid route selection failed with %v", err)
		}
	}
}
