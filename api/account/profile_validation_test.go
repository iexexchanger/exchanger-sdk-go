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

// TestProfileRejectsIncompleteSuccess checks that missing account identity or
// scope-authorized balance amounts cannot be mistaken for a valid profile.
func TestProfileRejectsIncompleteSuccess(t *testing.T) {
	cases := []struct {
		name   string
		result string
	}{
		{name: "empty profile", result: `{}`},
		{name: "invalid identifier", result: `{"id":0,"balance":null}`},
		{name: "missing available amount", result: `{"id":42,"balance":{"hold":"0","currency":"USD"}}`},
		{name: "missing hold amount", result: `{"id":42,"balance":{"available":"0","currency":"USD"}}`},
	}

	for _, testcase := range cases {
		t.Run(testcase.name, func(t *testing.T) {
			client := profileTestClient(t, testcase.result)
			_, err := client.Profile(t.Context())
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != "invalid client profile result" ||
				protocolError.Metadata.HTTPStatus != http.StatusOK || protocolError.Metadata.RequestID != "profile-request" {
				t.Fatalf("error = %#v, want invalid profile with response metadata", err)
			}
		})
	}
}

// TestProfileAllowsScopeGatedAndFallbackBalances preserves valid null balances
// and the producer's zero-amount fallback with an empty currency code.
func TestProfileAllowsScopeGatedAndFallbackBalances(t *testing.T) {
	for _, testcase := range []struct {
		name   string
		result string
	}{
		{name: "balance scope absent", result: `{"id":42,"balance":null}`},
		{name: "balance service fallback", result: `{"id":42,"balance":{"available":"0","hold":"0","currency":""}}`},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			client := profileTestClient(t, testcase.result)
			response, err := client.Profile(t.Context())
			if err != nil || response.Result.ID != 42 || response.Metadata.RequestID != "profile-request" {
				t.Fatalf("valid profile = %#v, error = %v", response, err)
			}
		})
	}
}

// profileTestClient creates a signed client against a local HTTP envelope.
func profileTestClient(t *testing.T, result string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || request.URL.Path != "/api/v3/private/client" {
			t.Errorf("unexpected profile request: %s %s", request.Method, request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"profile-request","correlation_id":"profile-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result)
		if err != nil {
			t.Errorf("write profile response: %v", err)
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
