package webhooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestSecretBearingValuesFormatSafelyForEveryVerb verifies that unsupported
// fmt verbs cannot bypass the redaction used by ordinary diagnostic paths.
func TestSecretBearingValuesFormatSafelyForEveryVerb(t *testing.T) {
	const secret = "synthetic-webhook-format-secret-never-log"
	secretValue := secret
	endpoint := Endpoint{ID: "endpoint-123", Secret: &secretValue}
	verifier, err := NewVerifier(secret)
	if err != nil {
		t.Fatal(err)
	}
	receipt := api.Response[EndpointResult]{Result: EndpointResult{Endpoint: endpoint}}
	nested := struct {
		Endpoint Endpoint
		Verifier *Verifier
	}{Endpoint: endpoint, Verifier: verifier}

	for _, verb := range []string{"%d", "%v", "%+v", "%#v", "%s", "%q", "%x", "%p", "%T", "%w"} {
		for name, value := range map[string]any{
			"endpoint value":   endpoint,
			"endpoint pointer": &endpoint,
			"verifier value":   *verifier,
			"verifier pointer": verifier,
			"nested receipt":   receipt,
			"nested struct":    nested,
		} {
			output := fmt.Sprintf(verb, value)
			if strings.Contains(output, secret) {
				t.Errorf("%s with %s exposed the signing secret: %s", name, verb, output)
			}
		}
	}

	encodedEndpoint, err := json.Marshal(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	encodedVerifier, err := json.Marshal(verifier)
	if err != nil {
		t.Fatal(err)
	}
	encodedReceipt, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	var logOutput bytes.Buffer
	slog.New(slog.NewJSONHandler(&logOutput, nil)).Info("webhook values",
		"endpoint", endpoint, "endpoint_pointer", &endpoint,
		"verifier", *verifier, "verifier_pointer", verifier,
		"receipt", receipt, "nested", nested)
	for name, output := range map[string]string{
		"endpoint JSON": string(encodedEndpoint),
		"verifier JSON": string(encodedVerifier),
		"receipt JSON":  string(encodedReceipt),
		"slog":          logOutput.String(),
	} {
		if strings.Contains(output, secret) {
			t.Errorf("%s exposed the signing secret: %s", name, output)
		}
	}
	if actual, present := endpoint.SigningSecret(); !present || actual != secret {
		t.Fatal("diagnostic formatting changed the explicit signing secret")
	}
}
