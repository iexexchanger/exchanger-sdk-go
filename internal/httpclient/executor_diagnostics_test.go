package httpclient_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// diagnosticTransport carries a synthetic secret to verify that executor
// diagnostics never recurse into a caller-provided transport implementation.
type diagnosticTransport struct {
	Secret string
}

// RoundTrip is unused because diagnostic tests never send a request.
func (transport diagnosticTransport) RoundTrip(_ *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("unused diagnostic transport")
}

// TestExecutorDiagnosticsHideCredentials checks direct and nested formatting
// of an executor under ordinary and incompatible fmt verbs.
func TestExecutorDiagnosticsHideCredentials(t *testing.T) {
	const token = "synthetic-executor-token-never-log"
	const secret = "synthetic-executor-secret-never-log"
	const transportSecret = "synthetic-transport-secret-never-log"
	origin, err := url.Parse("https://example.test")
	if err != nil {
		t.Fatal(err)
	}
	config := httpclient.Config{
		Origin: *origin, Token: token, Secret: secret,
		Transport: diagnosticTransport{Secret: transportSecret},
	}
	executor := httpclient.New(config)
	nested := struct{ Executor *httpclient.Executor }{Executor: executor}

	outputs := map[string]string{
		"config value":                fmt.Sprintf("%v", config),
		"config expanded":             fmt.Sprintf("%+v", config),
		"config Go":                   fmt.Sprintf("%#v", config),
		"config invalid verb":         formatDiagnostic("%d", config),
		"config pointer":              formatDiagnostic("%d", &config),
		"config pointer verb":         formatDiagnostic("%p", &config),
		"executor value":              fmt.Sprintf("%v", *executor),
		"executor expanded":           fmt.Sprintf("%+v", executor),
		"executor Go":                 fmt.Sprintf("%#v", executor),
		"executor invalid verb":       formatDiagnostic("%d", executor),
		"executor pointer verb":       formatDiagnostic("%p", executor),
		"executor value pointer verb": formatDiagnostic("%p", *executor),
		"nested executor":             fmt.Sprintf("%+v", nested),
		"nested invalid verb":         formatDiagnostic("%d", nested),
		"nested pointer verb":         formatDiagnostic("%p", &nested),
		"nested value pointer verb":   formatDiagnostic("%p", nested),
	}
	for _, verb := range []string{"%d", "%f", "%t", "%c", "%o", "%U", "%x", "%s", "%q", "%v", "%+v", "%#v"} {
		for _, value := range []any{config, &config, *executor, executor, nested, &nested} {
			name := verb + " " + fmt.Sprintf("%T", value)
			outputs[name] = formatDiagnostic(verb, value)
		}
	}
	encodedConfig, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	outputs["config JSON"] = string(encodedConfig)
	encodedConfigPointer, err := json.Marshal(&config)
	if err != nil {
		t.Fatal(err)
	}
	outputs["config pointer JSON"] = string(encodedConfigPointer)
	encodedExecutor, err := json.Marshal(executor)
	if err != nil {
		t.Fatal(err)
	}
	outputs["executor JSON"] = string(encodedExecutor)
	encodedExecutorValue, err := json.Marshal(*executor)
	if err != nil {
		t.Fatal(err)
	}
	outputs["executor value JSON"] = string(encodedExecutorValue)
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("executor", "config", config,
		"config_pointer", &config, "executor", executor)
	outputs["slog"] = logs.String()

	for name, output := range outputs {
		for _, sensitive := range []string{token, secret, transportSecret} {
			if strings.Contains(output, sensitive) {
				t.Errorf("%s exposed %q: %s", name, sensitive, output)
			}
		}
	}
}

// formatDiagnostic keeps the deliberately incompatible verb dynamic so go vet
// can inspect the production formatter rather than reject the test call.
func formatDiagnostic(format string, value any) string {
	return fmt.Sprintf(format, value)
}

// TestSDKClientDiagnosticsHideExecutorCredentials checks that the root and
// service wrappers cannot reveal the executor they contain by formatting.
func TestSDKClientDiagnosticsHideExecutorCredentials(t *testing.T) {
	const token = "synthetic-root-client-token-never-log"
	const secret = "synthetic-root-client-secret-never-log"
	client, err := exchanger.New(exchanger.Config{
		Origin: "https://example.test", BearerToken: token, HMACSecret: secret,
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]any{
		"root":         client,
		"platform":     client.Platform(),
		"exchange":     client.Exchange(),
		"orders":       client.Orders(),
		"verification": client.Verification(),
		"account":      client.Account(),
		"partner":      client.Partner(),
		"webhooks":     client.Webhooks(),
	} {
		for _, format := range []string{"%v", "%+v", "%#v", "%d"} {
			output := fmt.Sprintf(format, value)
			if strings.Contains(output, token) || strings.Contains(output, secret) {
				t.Errorf("%s %s exposed credentials: %s", name, format, output)
			}
		}
	}
}
