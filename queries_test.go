package exchanger_test

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// queryClient compares the URL received on the wire with the exact selected
// filters. QueryEscape round trips are important for addresses, cursors and
// positive time-zone offsets that include a literal plus sign.
func queryClient(t *testing.T, result string, expected url.Values) *exchanger.Client {
	t.Helper()
	return fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !reflect.DeepEqual(r.URL.Query(), expected) {
			t.Error("unexpected query filters")
		}
		if r.Header.Get("X-Locale") != "ru" || r.Header.Get("X-Correlation-Id") != "fixture-trace" {
			t.Error("request controls were dropped")
		}
		writeResult(t, w, http.StatusOK, result)
	})
}

// TestTypedFilters exercises the signed URL for each list family. The public
// query types must preserve exact money strings and independent identifiers
// and avoid sending default values as active filters.
func TestTypedFilters(t *testing.T) {
	ctx := t.Context()
	controls := exchanger.Options{Locale: "ru", CorrelationID: "fixture-trace"}
	requireResult := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	catalog := queryClient(t, "[]", url.Values{"filter[side]": {"both"}, "filter[network]": {"TRON"}})
	_, err := catalog.Catalog.PaymentSystems(ctx, exchanger.PaymentSystemQuery{Side: "both", Network: "TRON"}, controls)
	requireResult(err)
	reviews := queryClient(t, "[]", url.Values{
		"filter[rating]": {"4"}, "filter[created_from]": {"2026-12-01"}, "per_page": {"10"},
	})
	_, err = reviews.Account.Reviews(ctx, exchanger.ReviewQuery{
		Window: exchanger.Window{PerPage: 10}, Rating: new(int64(4)), CreatedFrom: "2026-12-01",
	}, controls)
	requireResult(err)
	referrals := queryClient(t, "[]", url.Values{"filter[client_id]": {"349"}, "filter[client_email]": {"a+b@example.test"}})
	_, err = referrals.Partners.Referrals(ctx, exchanger.ReferralQuery{ClientID: 349, ClientEmail: "a+b@example.test"}, controls)
	requireResult(err)
	exchanges := queryClient(t, "[]", url.Values{
		"filter[order_public_id]": {"order-34"}, "filter[bonus_min]": {"0.010000"},
	})
	_, err = exchanges.Partners.Exchanges(ctx, exchanger.PartnerExchangeQuery{
		OrderPublicID: "order-34", BonusMin: "0.010000",
	}, controls)
	requireResult(err)
	payouts := queryClient(t, "[]", url.Values{"filter[status]": {"pending"}, "filter[amount_max]": {"120.009000"}})
	_, err = payouts.Payouts.List(ctx, exchanger.PayoutQuery{Status: "pending", AmountMax: "120.009000"}, controls)
	requireResult(err)
	events := queryClient(t, `{"events":[]}`, url.Values{
		"filter[event_type]": {"order.status_changed"}, "filter[resource_id]": {"order/42"},
	})
	_, err = events.Notifications.Events(ctx, exchanger.EventQuery{
		EventType: "order.status_changed", ResourceID: "order/42",
	}, controls)
	requireResult(err)
	const offset = "2026-10-01T00:00:00+04:00"
	const eventID = "59bc1471-0038-4111-97b6-5ebb045e2aca"
	deliveries := queryClient(t, `{"deliveries":[]}`, url.Values{
		"filter[endpoint_id]": {receiverID}, "filter[event_id]": {eventID}, "filter[created_to]": {offset},
	})
	_, err = deliveries.Notifications.Deliveries(ctx, exchanger.DeliveryQuery{
		EndpointID: receiverID, EventID: eventID, CreatedTo: offset,
	}, controls)
	requireResult(err)
}

// TestVerificationSelectors checks all three accepted forms against the
// request URL. Empty fields must stay omitted so no second selector can
// reach the server through default query values.
func TestVerificationSelectors(t *testing.T) {
	result := string(resultFixtures(t)["Verification.Requirements"])
	controls := exchanger.Options{Locale: "ru", CorrelationID: "fixture-trace"}
	for _, test := range []struct {
		query exchanger.VerificationQuery
		want  url.Values
	}{
		{exchanger.VerificationQuery{Order: "15"}, url.Values{"order": {"15"}}},
		{exchanger.VerificationQuery{RouteID: 7}, url.Values{"route_id": {"7"}}},
		{
			exchanger.VerificationQuery{IncomePaymentSystem: 1, OutcomePaymentSystem: 2},
			url.Values{"income_payment_system": {"1"}, "outcome_payment_system": {"2"}},
		},
	} {
		client := queryClient(t, result, test.want)
		if _, err := client.Verification.Requirements(t.Context(), test.query, controls); err != nil {
			t.Fatal(err)
		}
	}
}

// TestInvalidSelectors ensures incomplete pairs, invalid ratings and mixed
// pagination modes fail locally. None of these errors should require a nonce
// or reveal any private identifier to a remote installation.
func TestInvalidSelectors(t *testing.T) {
	ctx := t.Context()
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("an invalid selector reached HTTP") })
	for _, selection := range []exchanger.Selector{
		{}, {RouteID: -1}, {RouteID: 7, FromCurrencyID: -2}, {FromCurrencyID: 1}, {ToCurrencyID: 2}, {From: "USD", To: " "}, {To: "BTC"},
		{RouteID: 7, From: "USD", ToCurrencyID: 5}, {RouteID: 7, To: " "},
		{From: "USD", FromCurrencyID: 1, To: "BTC"}, {From: "USD", To: "BTC", ToCurrencyID: 5},
	} {
		if _, err := client.Catalog.Resolve(ctx, selection); !isInvalid(err) {
			t.Fatal("route lookup accepted an invalid selector")
		}
		if _, err := client.Catalog.Capabilities(ctx, selection); !isInvalid(err) {
			t.Fatal("capabilities lookup accepted an invalid selector")
		}
	}
	for _, query := range []exchanger.VerificationQuery{
		{},
		{IncomePaymentSystem: 1},
		{OutcomePaymentSystem: 2},
		{Order: "15", RouteID: 7},
		{Order: "15", IncomePaymentSystem: 1},
		{Order: "15", IncomePaymentSystem: 1, OutcomePaymentSystem: 2},
		{RouteID: 7, OutcomePaymentSystem: 2},
		{RouteID: 7, IncomePaymentSystem: 1, OutcomePaymentSystem: 2},
		{Order: " "},
		{Order: "0"},
		{Order: strings.Repeat("x", 129)},
	} {
		if _, err := client.Verification.Requirements(ctx, query); !isInvalid(err) {
			t.Error("invalid verification context accepted")
		}
	}
	for _, rating := range []int64{-1, 0, 6} {
		if _, err := client.Account.Reviews(ctx, exchanger.ReviewQuery{Rating: &rating}); !isInvalid(err) {
			t.Fatalf("invalid rating %d accepted", rating)
		}
	}
	for _, window := range []exchanger.Window{
		{Page: -1}, {PerPage: 101}, {Mode: "unknown"}, {Page: 1, Cursor: "opaque"}, {Mode: "page", Cursor: "opaque"},
	} {
		if _, err := client.Catalog.Routes(ctx, exchanger.RouteQuery{Window: window}); !isInvalid(err) {
			t.Fatal("inconsistent page controls accepted")
		}
	}
	if _, err := client.Orders.Find(ctx, strings.Repeat("%", 2<<20)); !isInvalid(err) {
		t.Fatal("oversized path accepted")
	}
	if _, err := client.Orders.Find(ctx, "order", exchanger.Options{}, exchanger.Options{}); !isInvalid(err) {
		t.Fatal("conflicting request controls accepted")
	}
}
