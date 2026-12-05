package httpclient

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestResultItemLimitCountsOnlyThePage checks exact limits while leaving
// nested collections and quoted punctuation out of the page count.
func TestResultItemLimitCountsOnlyThePage(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		limit int64
		want  bool
	}{
		{name: "empty", raw: `[]`, limit: 1, want: true},
		{name: "one nested item", raw: `[{"items":[0,1,2,3]}]`, limit: 1, want: true},
		{name: "quoted separators", raw: `["[{},]","\\\"[,]",null]`, limit: 3, want: true},
		{name: "one too many", raw: `["[{},]","\\\"[,]",null]`, limit: 2},
		{name: "object result", raw: `{"items":[0,1,2,3]}`, limit: 1, want: true},
		{name: "disabled", raw: `[0,1]`, limit: 0, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !json.Valid([]byte(test.raw)) {
				t.Fatal("test fixture is invalid JSON")
			}
			if got := withinResultItemLimit([]byte(test.raw), test.limit); got != test.want {
				t.Fatalf("result item limit = %t, want %t", got, test.want)
			}
		})
	}

	hundred := "[" + strings.Repeat("{},", 99) + "{}]"
	oneMore := "[" + strings.Repeat("{},", 100) + "{}]"
	if !withinResultItemLimit([]byte(hundred), MaxPageItems) ||
		withinResultItemLimit([]byte(oneMore), MaxPageItems) {
		t.Fatal("server page-size boundary 100/101 was not enforced")
	}
}

// TestResultFieldItemLimitCountsEveryMatchingWrapperKey checks exact page
// boundaries, escaped and folded keys, and duplicate keys visited by JSON.
func TestResultFieldItemLimitCountsEveryMatchingWrapperKey(t *testing.T) {
	hundred := "[" + strings.Repeat("{},", 99) + "{}]"
	oneMore := "[" + strings.Repeat("{},", 100) + "{}]"
	for _, testcase := range []struct {
		name  string
		raw   string
		field string
		limit int64
		want  bool
	}{
		{name: "exact", raw: `{"events":` + hundred + `}`, field: "events", limit: MaxPageItems, want: true},
		{name: "over", raw: `{"events":` + oneMore + `}`, field: "events", limit: MaxPageItems},
		{name: "escaped key", raw: `{"\u0065vents":` + oneMore + `}`, field: "events", limit: MaxPageItems},
		{name: "folded key", raw: `{"EVENTS":` + oneMore + `}`, field: "events", limit: MaxPageItems},
		{name: "oversized duplicate before small page", raw: `{"events":` + oneMore + `,"events":[]}`, field: "events", limit: MaxPageItems},
		{name: "unrelated nested array", raw: `{"other":{"events":` + oneMore + `},"events":[]}`, field: "events", limit: MaxPageItems, want: true},
		{name: "missing field", raw: `{"other":` + oneMore + `}`, field: "events", limit: MaxPageItems, want: true},
		{name: "non-object result", raw: oneMore, field: "events", limit: MaxPageItems, want: true},
		{name: "disabled", raw: `{"events":` + oneMore + `}`, field: "events", limit: 0, want: true},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			if !json.Valid([]byte(testcase.raw)) {
				t.Fatal("test fixture is invalid JSON")
			}
			if got := withinResultFieldItemLimit([]byte(testcase.raw), testcase.field, testcase.limit); got != testcase.want {
				t.Fatalf("wrapped page limit = %t, want %t", got, testcase.want)
			}
		})
	}
}

// wrappedPageProbe exposes nested page entries to the typed decode counter.
type wrappedPageProbe struct {
	Events []decodingProbe `json:"events"`
}

// TestWrappedPageLimitPrecedesTypedDecoding proves a rejected object-shaped
// page never invokes the entry type's JSON decoder.
func TestWrappedPageLimitPrecedesTypedDecoding(t *testing.T) {
	for _, testcase := range []struct {
		name       string
		itemCount  int
		wantDecode int32
	}{
		{name: "exact", itemCount: 100, wantDecode: 100},
		{name: "over", itemCount: 101, wantDecode: 0},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			page := `{"events":[` + strings.Repeat("{},", testcase.itemCount-1) +
				`{}]}`
			body := `{"state":0,"message":"OK","result":` + page +
				`,"meta":{"request_id":"wrapped-request","correlation_id":"wrapped-request","timestamp":"2026-11-21T18:40:40Z"}}`
			executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("X-Request-Id", "wrapped-header")
				if _, err := io.WriteString(writer, body); err != nil {
					t.Error(err)
				}
			})
			decodedProbeCalls.Store(0)
			response, err := Do[wrappedPageProbe](t.Context(), executor, Request{
				Method: http.MethodGet, Path: "/private/webhooks/events", Signed: true,
				MaxResultItems: MaxPageItems, MaxResultItemsField: "events",
			})
			if testcase.wantDecode > 0 {
				if err != nil || decodedProbeCalls.Load() != testcase.wantDecode ||
					len(response.Result.Events) != testcase.itemCount {
					t.Fatalf("exact wrapped page: error=%v, typed decodes=%d, result=%#v", err, decodedProbeCalls.Load(), response.Result)
				}
				return
			}
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "API result exceeds the page size limit" ||
				protocolError.Metadata.RequestID != "wrapped-request" || decodedProbeCalls.Load() != 0 {
				t.Fatalf("oversized wrapped page reached typed decoding: error=%#v, calls=%d", err, decodedProbeCalls.Load())
			}
		})
	}
}

// TestPaginatedResultLimitPrecedesTypedDecoding verifies that a malicious
// 101-item response is rejected before its typed page allocates or validates.
func TestPaginatedResultLimitPrecedesTypedDecoding(t *testing.T) {
	for _, test := range []struct {
		name       string
		items      int
		wantDecode int32
	}{
		{name: "exact", items: 100, wantDecode: 100},
		{name: "over", items: 101, wantDecode: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := `{"state":0,"message":"OK","result":[` + strings.Repeat("{},", test.items-1) +
				`{}],"meta":{"request_id":"page-request","correlation_id":"page-request","timestamp":"2026-11-21T18:40:40Z","summary":{"by_currency":[` +
				strings.Repeat("{},", 100) + `{}]}}}`
			executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("X-Request-Id", "page-header")
				if _, err := io.WriteString(writer, body); err != nil {
					t.Error(err)
				}
			})
			decodedProbeCalls.Store(0)
			response, err := Do[[]decodingProbe](t.Context(), executor, Request{
				Method: http.MethodGet, Path: "/private/exchange/orders", MaxResultItems: MaxPageItems,
			})
			if test.wantDecode > 0 {
				if err != nil || decodedProbeCalls.Load() != test.wantDecode || response.Metadata.RequestID != "page-request" ||
					!strings.Contains(string(response.Metadata.Summary), "by_currency") {
					t.Fatalf("exact page: error=%v, typed decodes=%d, metadata=%#v", err, decodedProbeCalls.Load(), response.Metadata)
				}
				return
			}
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "API result exceeds the page size limit" ||
				protocolError.Metadata.RequestID != "page-request" || decodedProbeCalls.Load() != 0 {
				t.Fatalf("oversized page reached typed decoding: error=%#v, calls=%d", err, decodedProbeCalls.Load())
			}
		})
	}
}
