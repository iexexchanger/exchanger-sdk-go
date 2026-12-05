package account

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// TestReviewsRejectsIncompleteItems checks every element in a successful list
// before a caller can mistake an empty review model for a published review.
func TestReviewsRejectsIncompleteItems(t *testing.T) {
	for _, testcase := range []struct {
		name   string
		result string
	}{
		{name: "empty item", result: `[{}]`},
		{name: "missing identifier", result: `[{"status":{"id":1,"name":"published"}}]`},
		{name: "missing status", result: `[{"id":42}]`},
		{name: "incomplete second item", result: `[{"id":42,"status":{"id":1,"name":"published"}},{}]`},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			client := reviewTestClient(t, http.MethodGet, http.StatusOK, testcase.result)
			_, err := client.Reviews(t.Context(), nil)
			assertReviewProtocolError(t, err, "invalid reviews result", http.StatusOK)
		})
	}
}

// TestReviewsAllowsEmptyAndNullableResults keeps a valid empty list and
// privacy-related null review fields usable.
func TestReviewsAllowsEmptyAndNullableResults(t *testing.T) {
	for _, testcase := range []struct {
		name   string
		result string
		count  int
	}{
		{name: "empty list", result: `[]`, count: 0},
		{name: "nullable details", result: `[{"id":42,"status":{"id":1,"name":"published"},"name":null,"text":null,"rating":0,"order":null}]`, count: 1},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			client := reviewTestClient(t, http.MethodGet, http.StatusOK, testcase.result)
			response, err := client.Reviews(t.Context(), nil)
			if err != nil || len(response.Result) != testcase.count || response.Metadata.RequestID != "review-request" {
				t.Fatalf("valid review list = %#v, error = %v", response, err)
			}
		})
	}
}

// TestCreateReviewRejectsIncompleteReceipt checks that a successful write
// supplies a usable review identity and moderation state.
func TestCreateReviewRejectsIncompleteReceipt(t *testing.T) {
	for _, testcase := range []struct {
		name   string
		result string
	}{
		{name: "empty result", result: `{}`},
		{name: "empty review", result: `{"review":{}}`},
		{name: "missing status", result: `{"review":{"id":42}}`},
		{name: "missing identifier", result: `{"review":{"status":{"id":0,"name":"moderation"}}}`},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			client := reviewTestClient(t, http.MethodPost, http.StatusCreated, testcase.result)
			_, err := client.CreateReview(t.Context(), ReviewRequest{Name: "Example", Text: "Review", OrderID: "order-42"})
			assertReviewProtocolError(t, err, "invalid review result", http.StatusCreated)
		})
	}
}

// TestCreateReviewAllowsModerationStatus retains the producer's numeric zero
// moderation status and nullable order information.
func TestCreateReviewAllowsModerationStatus(t *testing.T) {
	client := reviewTestClient(t, http.MethodPost, http.StatusCreated,
		`{"review":{"id":42,"status":{"id":0,"name":"moderation","is_published":false},"name":null,"text":null,"order":null}}`)
	response, err := client.CreateReview(t.Context(), ReviewRequest{Name: "Example", Text: "Review", OrderID: "order-42"})
	if err != nil || response.Result.Review.ID != 42 || response.Result.Review.Status.Name != "moderation" {
		t.Fatalf("valid review receipt = %#v, error = %v", response, err)
	}
}

// assertReviewProtocolError checks the typed failure and retained HTTP tracing.
func assertReviewProtocolError(t *testing.T, err error, reason string, status int) {
	t.Helper()
	protocolError, ok := errors.AsType[*api.ProtocolError](err)
	if !ok || protocolError.Reason != reason || protocolError.Metadata.HTTPStatus != status ||
		protocolError.Metadata.RequestID != "review-request" {
		t.Fatalf("error = %#v, want %s with response metadata", err, reason)
	}
}

// reviewTestClient serves one synthetic review result through the signed API.
func reviewTestClient(t *testing.T, method string, status int, result string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != method || request.URL.Path != "/api/v3/private/reviews" {
			t.Errorf("unexpected review request: %s %s", request.Method, request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"review-request","correlation_id":"review-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result)
		if err != nil {
			t.Errorf("write review response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	origin, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return New(httpclient.New(httpclient.Config{
		Origin: *origin, Token: "synthetic-token", Secret: "synthetic-secret", Timeout: 5 * time.Second,
	}))
}
