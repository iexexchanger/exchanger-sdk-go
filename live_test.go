package exchanger_test

import (
	"context"
	"os"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/platform"
)

// TestLivePing checks both ping operations on an explicitly configured test installation.
func TestLivePing(t *testing.T) {
	origin := os.Getenv("IEX_SDK_TEST_ORIGIN")
	token := os.Getenv("IEX_SDK_TEST_BEARER_TOKEN")
	secret := os.Getenv("IEX_SDK_TEST_HMAC_SECRET")
	if origin == "" && token == "" && secret == "" {
		t.Skip("set IEX_SDK_TEST_ORIGIN, IEX_SDK_TEST_BEARER_TOKEN and IEX_SDK_TEST_HMAC_SECRET")
	}
	if origin == "" || token == "" || secret == "" {
		t.Fatal("live ping requires all three IEX_SDK_TEST_* variables")
	}

	config := exchanger.Config{Origin: origin, AllowInsecureLoopback: true}
	publicClient, err := exchanger.New(config)
	if err != nil {
		t.Fatal(err)
	}
	config.BearerToken = token
	config.HMACSecret = secret
	signedClient, err := exchanger.New(config)
	if err != nil {
		t.Fatal(err)
	}

	var publicSite string
	requestIDs := make(map[string]struct{})
	for _, test := range []struct {
		name string
		ping func(context.Context) (api.Response[platform.PingResult], error)
	}{
		{name: "public", ping: publicClient.Platform().Ping},
		{name: "signed", ping: signedClient.Platform().PrivatePing},
		{name: "signed_again", ping: signedClient.Platform().PrivatePing},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := test.ping(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if result.Result.Status != "ok" || result.Result.SiteName == "" || result.Result.Time.IsZero() ||
				result.Metadata.RequestID == "" || result.Metadata.CorrelationID == "" || result.Metadata.Timestamp.IsZero() {
				t.Fatal("unexpected ping result or incomplete tracing metadata")
			}
			if test.name == "public" {
				publicSite = result.Result.SiteName
			} else if publicSite != "" && result.Result.SiteName != publicSite {
				t.Fatal("signed and public pings returned different installation names")
			}
			if _, exists := requestIDs[result.Metadata.RequestID]; exists {
				t.Fatal("a separate HTTP request returned a duplicate request ID")
			}
			requestIDs[result.Metadata.RequestID] = struct{}{}
			t.Logf("HTTP %d, status=%s, time=%s", result.Metadata.HTTPStatus, result.Result.Status, result.Result.Time)
		})
	}
}
