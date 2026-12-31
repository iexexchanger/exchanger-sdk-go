package exchanger_test

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"sync/atomic"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// pageService constructs one order client with an observable page sequence.
// Any unexpected fetch fails immediately, including attempts after a break.
func pageService(t *testing.T, metadata ...string) (*exchanger.History, *atomic.Int32) {
	t.Helper()
	count := new(atomic.Int32)
	executor := fixtureClient(t, func(writer http.ResponseWriter, request *http.Request) {
		index := int(count.Add(1)) - 1
		if index >= len(metadata) {
			t.Errorf("unexpected page %d", index+1)
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		const envelope = `{"state":0,"message":"OK","result":[],"meta":{"request_id":"page-test","correlation_id":"test","timestamp":"2026-12-05T16:13:12Z","pagination":%s}}`
		if _, err := fmt.Fprintf(writer, envelope, metadata[index]); err != nil {
			t.Error(err)
		}
	})
	return executor.History, count
}

// TestOrderPagesAreLazy exercises both ways of bounding a traversal.
// Reusing the same sequence must start from the caller's original page.
func TestOrderPagesAreLazy(t *testing.T) {
	const first = `{"mode":"page","per_page":25,"current_page":3,"has_more":true,"last_page":9,"total":202}`
	const second = `{"mode":"page","per_page":25,"current_page":4,"has_more":true,"last_page":9,"total":202}`
	service, count := pageService(t, first, first, second)
	pages := service.Pages(t.Context(), exchanger.OrderQuery{Window: exchanger.Window{Page: 3}}, 2)
	if count.Load() != 0 {
		t.Fatal("prepared iterator fetched a page")
	}
	for _, err := range pages {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if count.Load() != 1 {
		t.Fatal("breaking the iteration must stop before the next fetch")
	}
	var last *exchanger.Result[[]exchanger.Order]
	for page, err := range pages {
		if err != nil {
			t.Fatal(err)
		}
		last = page
	}
	if count.Load() != 3 || !last.Meta.Pagination.HasMore || *last.Meta.Pagination.CurrentPage != 4 {
		t.Fatal("page budget must preserve the last continuation")
	}
}

// TestOrderPagesKeepCursorFilters checks the actual signed URL of each page.
// The continuation carries only the server's opaque cursor and the original
// controls, including the exact amount and both selected status keys.
func TestOrderPagesKeepCursorFilters(t *testing.T) {
	var calls atomic.Int32
	executor := fixtureClient(t, func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		if query.Get("filter[status][0]") != "paid" || query.Get("filter[status][1]") != "completed" ||
			query.Get("filter[amount_min]") != "0.0100" || query.Get("sort") != "-id" ||
			query.Get("pagination") != "cursor" || query.Get("per_page") != "10" || query.Has("page") {
			t.Errorf("unexpected query %v", query)
		}
		current := calls.Add(1)
		if current == 1 && query.Has("cursor") || current == 2 && query.Get("cursor") != "opaque+/=" {
			t.Errorf("wrong cursor at request %d", current)
		}
		writer.Header().Set("Content-Type", "application/json")
		const first = `{"mode":"cursor","sort":["-id"],"cursor":null,"next_cursor":"opaque+/=","per_page":10,"has_more":true}`
		const second = `{"mode":"cursor","sort":["-id"],"cursor":"opaque+/=","next_cursor":null,"per_page":10,"has_more":false}`
		pagination := first
		if current > 1 {
			pagination = second
		}
		const envelope = `{"state":0,"message":"OK","result":[{"id":%d,"public_id":"order",` + sampleOrderTerms + `}],"meta":{"request_id":"page-test","correlation_id":"test","timestamp":"2026-12-05T16:13:12Z","pagination":%s}}`
		if _, err := fmt.Fprintf(writer, envelope, current, pagination); err != nil {
			t.Error(err)
		}
	})
	service := executor.History
	params := exchanger.OrderQuery{
		Window:    exchanger.Window{Mode: "cursor", PerPage: 10},
		Sort:      "-id",
		Status:    []string{"paid", "completed"},
		AmountMin: "0.0100",
	}
	var seen int64
	for page, err := range service.Pages(t.Context(), params, 5) {
		if err != nil {
			t.Fatal(err)
		}
		seen++
		if len(page.Data) != 1 || page.Data[0].ID != seen {
			t.Fatal("unexpected order page")
		}
	}
	if seen != 2 || calls.Load() != 2 || params.Cursor != "" {
		t.Fatal("the iterator must stop on the last server page")
	}
}

// TestOrderPagesRejectInvalidContinuations checks that missing metadata,
// mismatched page numbers and cursor cycles cannot silently skip results.
func TestOrderPagesRejectInvalidContinuations(t *testing.T) {
	for _, tc := range []struct {
		name     string
		params   exchanger.OrderQuery
		metadata []string
	}{
		{"missing", exchanger.OrderQuery{}, []string{`null`}},
		{"wrong page", exchanger.OrderQuery{}, []string{`{"mode":"page","per_page":25,"current_page":2,"total":77,"last_page":4,"has_more":true}`}},
		{"missing flag", exchanger.OrderQuery{}, []string{`{"mode":"page","per_page":25,"current_page":1}`}},
		{"missing cursor", exchanger.OrderQuery{Window: exchanger.Window{Mode: "cursor"}}, []string{`{"mode":"cursor","sort":["-id"],"per_page":25,"has_more":true}`}},
		{"switched mode", exchanger.OrderQuery{Window: exchanger.Window{Mode: "cursor"}}, []string{`{"mode":"page","per_page":25,"current_page":1,"total":0,"last_page":1,"has_more":false}`}},
		{
			name:     "missing resumed cursor",
			params:   exchanger.OrderQuery{Window: exchanger.Window{Cursor: "first"}},
			metadata: []string{`{"mode":"cursor","sort":["-id"],"per_page":25,"has_more":false}`},
		},
		{
			name:     "null resumed cursor",
			params:   exchanger.OrderQuery{Window: exchanger.Window{Cursor: "first"}},
			metadata: []string{`{"mode":"cursor","sort":["-id"],"cursor":null,"per_page":25,"has_more":false}`},
		},
		{
			name:     "requested direction reversed",
			params:   exchanger.OrderQuery{Window: exchanger.Window{Mode: "cursor"}, Sort: "id"},
			metadata: []string{`{"mode":"cursor","sort":["-id"],"cursor":null,"next_cursor":null,"per_page":25,"has_more":false}`},
		},
		{
			name:   "resumed direction changed",
			params: exchanger.OrderQuery{Window: exchanger.Window{Cursor: "start"}},
			metadata: []string{
				`{"mode":"cursor","sort":["id"],"cursor":"start","next_cursor":"next","per_page":25,"has_more":true}`,
				`{"mode":"cursor","sort":["-id"],"cursor":"next","next_cursor":null,"per_page":25,"has_more":false}`,
			},
		},
		{
			name:   "cursor cycle",
			params: exchanger.OrderQuery{Window: exchanger.Window{Cursor: "first"}},
			metadata: []string{
				`{"mode":"cursor","sort":["-id"],"cursor":"first","per_page":25,"has_more":true,"next_cursor":"second"}`,
				`{"mode":"cursor","sort":["-id"],"cursor":"second","per_page":25,"has_more":true,"next_cursor":"first"}`,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, count := pageService(t, tc.metadata...)
			failures := 0
			for _, err := range service.Pages(t.Context(), tc.params, 4) {
				if err == nil {
					continue
				}
				failures++
				if _, ok := errors.AsType[*exchanger.ProtocolError](err); !ok {
					t.Fatalf("unexpected error %T", err)
				}
			}
			if failures != 1 || int(count.Load()) != len(tc.metadata) {
				t.Fatalf("errors %d, calls %d", failures, count.Load())
			}
		})
	}
}

// TestOrderPagesLocalFailures requires a positive budget, compatible filters
// and a live context before the first signed request leaves the process.
func TestOrderPagesLocalFailures(t *testing.T) {
	service, count := pageService(t)
	failures := 0
	for _, err := range service.Pages(t.Context(), exchanger.OrderQuery{}, 0) {
		if _, ok := errors.AsType[*exchanger.ValidationError](err); !ok {
			t.Fatalf("expected invalid limit, got %v", err)
		}
		failures++
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, err := range service.Pages(ctx, exchanger.OrderQuery{}, 1) {
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}
		failures++
	}
	params := exchanger.OrderQuery{StatusID: 1, Status: []string{"paid"}}
	if _, err := service.List(t.Context(), params); err == nil || failures != 2 || count.Load() != 0 {
		t.Fatal("invalid or canceled requests must stop before transport")
	}
}

// TestResourcePageBindings checks all lazy list helpers against real wire
// paths. Empty pages still carry the caller's page size and trace metadata.
func TestResourcePageBindings(t *testing.T) {
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("per_page") != "2" {
			t.Error("iterator lost the requested page size")
		}
		result := "[]"
		switch r.URL.Path {
		case "/api/v3/private/webhooks/events":
			result = `{"events":[]}`
		case "/api/v3/private/webhooks/deliveries":
			result = `{"deliveries":[]}`
		}
		const envelope = `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"%s","correlation_id":"trace",` +
			`"timestamp":"2026-10-01T00:00:00Z","pagination":{"mode":"page","current_page":1,"total":0,` +
			`"last_page":1,"per_page":2,"has_more":false}}}`
		w.Header().Set("Content-Type", "application/json")
		if _, err := fmt.Fprintf(w, envelope, result, r.URL.Path); err != nil {
			t.Error(err)
		}
	})
	ctx := t.Context()
	window := exchanger.Window{PerPage: 2}
	assertOnlyPage(t, "exchange/payment-systems", client.Catalog.PaymentSystemPages(
		ctx, exchanger.PaymentSystemQuery{Window: window}, 2,
	))
	assertOnlyPage(t, "exchange/routes", client.Catalog.RoutePages(ctx, exchanger.RouteQuery{Window: window}, 2))
	assertOnlyPage(t, "orders", client.History.Pages(ctx, exchanger.OrderQuery{Window: window}, 2))
	assertOnlyPage(t, "reviews", client.Account.ReviewPages(ctx, exchanger.ReviewQuery{Window: window}, 2))
	assertOnlyPage(t, "partner/exchanges", client.Partners.ExchangePages(
		ctx, exchanger.PartnerExchangeQuery{Window: window}, 2,
	))
	assertOnlyPage(t, "partner/referrals", client.Partners.ReferralPages(
		ctx, exchanger.ReferralQuery{Window: window}, 2,
	))
	assertOnlyPage(t, "partner/payouts", client.Payouts.Pages(ctx, exchanger.PayoutQuery{Window: window}, 2))
	assertOnlyPage(t, "webhooks/events", client.Notifications.EventPages(ctx, exchanger.EventQuery{Window: window}, 2))
	assertOnlyPage(t, "webhooks/deliveries", client.Notifications.DeliveryPages(
		ctx, exchanger.DeliveryQuery{Window: window}, 2,
	))
}

// assertOnlyPage requires exactly one terminal page from a resource-specific
// iterator. The fixture echoes the path so a wrong operation cannot pass
// simply because an unrelated method also returns an empty collection.
func assertOnlyPage[T any](t *testing.T, path string, sequence iter.Seq2[*exchanger.Result[T], error]) {
	t.Helper()
	count := 0
	for page, err := range sequence {
		if err != nil {
			t.Fatal(err)
		}
		if page.Meta.RequestID != "/api/v3/private/"+path || page.Meta.Pagination.HasMore {
			t.Fatalf("incorrect page returned for %s", path)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("expected one request to %s, got %d", path, count)
	}
}

// TestReceiptContinuation checks the after-ID sequence independently of the
// page iterators. A caller may checkpoint only the last visible receipt in
// a strictly increasing batch, even when earlier receipts have been removed.
func TestReceiptContinuation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		document string
		valid    bool
	}{
		{"continued", `{"receipts":[{"id":7},{"id":11}],"next_after_id":11}`, true},
		{"last", `{"receipts":[{"id":7}],"next_after_id":null}`, true},
		{"empty", `{"receipts":[],"next_after_id":null}`, true},
		{"empty continuation", `{"receipts":[],"next_after_id":5}`, false},
		{"already seen", `{"receipts":[{"id":5}],"next_after_id":null}`, false},
		{"repeated", `{"receipts":[{"id":7},{"id":7}],"next_after_id":7}`, false},
		{"descending", `{"receipts":[{"id":9},{"id":7}],"next_after_id":7}`, false},
		{"skipped", `{"receipts":[{"id":7},{"id":9}],"next_after_id":10}`, false},
		{"too many", `{"receipts":[{"id":7},{"id":8},{"id":9}],"next_after_id":null}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeResult(t, w, 200, tc.document)
			})
			batch, err := client.Payments.Receipts(t.Context(), "order", exchanger.ReceiptQuery{AfterID: 5, Limit: 2})
			if tc.valid {
				if err != nil || batch == nil {
					t.Fatalf("valid receipt batch: %v", err)
				}
				return
			}
			var failure *exchanger.ProtocolError
			if batch != nil || !errors.As(err, &failure) || failure.Meta.RequestID != "contract" {
				t.Fatalf("bad continuation accepted or lost metadata: %v", err)
			}
		})
	}
}
