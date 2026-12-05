package exchanger_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestClientDiagnosticsDoNotExposeCredentials covers services whose internal
// executor stores reusable credentials beneath otherwise harmless client types.
func TestClientDiagnosticsDoNotExposeCredentials(t *testing.T) {
	const token = "synthetic-nested-bearer-never-log"
	const secret = "synthetic-nested-hmac-never-log"
	client, err := exchanger.New(exchanger.Config{
		Origin: "https://example.test", BearerToken: token, HMACSecret: secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]any{
		"root pointer":         client,
		"root value":           *client,
		"platform pointer":     client.Platform(),
		"platform value":       *client.Platform(),
		"exchange pointer":     client.Exchange(),
		"exchange value":       *client.Exchange(),
		"orders pointer":       client.Orders(),
		"orders value":         *client.Orders(),
		"verification pointer": client.Verification(),
		"verification value":   *client.Verification(),
		"account pointer":      client.Account(),
		"account value":        *client.Account(),
		"partner pointer":      client.Partner(),
		"partner value":        *client.Partner(),
		"webhooks pointer":     client.Webhooks(),
		"webhooks value":       *client.Webhooks(),
	}
	for name, value := range values {
		for context, probe := range map[string]any{
			"direct": value,
			"nested": struct{ Service any }{Service: value},
		} {
			for _, verb := range []string{"%v", "%+v", "%#v", "%d", "%f", "%t", "%x", "%s", "%q", "%p", "%w"} {
				formatted := fmt.Sprintf(verb, probe)
				if strings.Contains(formatted, token) || strings.Contains(formatted, secret) {
					t.Errorf("%s %s with %s exposed a credential: %s", name, context, verb, formatted)
				}
				if verb == "%w" {
					wrapped := fmt.Errorf(verb, probe)
					if strings.Contains(wrapped.Error(), token) || strings.Contains(wrapped.Error(), secret) {
						t.Errorf("%s %s with fmt.Errorf %%w exposed a credential: %s", name, context, wrapped)
					}
				}
			}
		}
		var output bytes.Buffer
		slog.New(slog.NewJSONHandler(&output, nil)).Info("client diagnostic", "service", value)
		if strings.Contains(output.String(), token) || strings.Contains(output.String(), secret) {
			t.Errorf("%s structured log exposed a credential: %s", name, output.String())
		}
	}
}
