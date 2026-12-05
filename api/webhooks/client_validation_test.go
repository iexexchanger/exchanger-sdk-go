package webhooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// TestSecretWritesRejectIncompleteReceipts checks that a successful HTTP write
// cannot conceal the only copy of a newly issued webhook signing secret.
func TestSecretWritesRejectIncompleteReceipts(t *testing.T) {
	operations := []struct {
		name   string
		status int
		call   func(context.Context, *Client) error
	}{
		{
			name: "create", status: http.StatusCreated,
			call: func(ctx context.Context, client *Client) error {
				_, err := client.Create(ctx, CreateRequest{
					Name: "test", URL: "https://receiver.example.test/hook", Events: []string{"order.status_changed"},
				}, api.RequestOptions{IdempotencyKey: "sdk-webhook-create-test"})
				return err
			},
		},
		{
			name: "rotate", status: http.StatusOK,
			call: func(ctx context.Context, client *Client) error {
				_, err := client.RotateSecret(ctx, "endpoint-123", api.RequestOptions{IdempotencyKey: "sdk-webhook-rotate-test"})
				return err
			},
		},
	}
	results := []struct {
		name   string
		result string
	}{
		{name: "missing endpoint", result: `{}`},
		{name: "missing secret", result: `{"endpoint":{"id":"endpoint-123"}}`},
		{name: "empty secret", result: `{"endpoint":{"id":"endpoint-123","secret":""}}`},
		{name: "missing identifier", result: `{"endpoint":{"secret":"synthetic-webhook-secret"}}`},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			for _, result := range results {
				t.Run(result.name, func(t *testing.T) {
					client := endpointTestClient(t, operation.status, result.result)
					err := operation.call(t.Context(), client)
					protocolError, ok := errors.AsType[*api.ProtocolError](err)
					if !ok || protocolError.Reason != "invalid webhook secret receipt" ||
						protocolError.Metadata.HTTPStatus != operation.status ||
						protocolError.Metadata.RequestID != "webhook-request" {
						t.Fatalf("error = %#v, want invalid secret receipt with response metadata", err)
					}
					if strings.Contains(fmt.Sprintf("%#v", err), "synthetic-webhook-secret") {
						t.Fatal("malformed receipt disclosed the signing secret through its error")
					}
				})
			}
		})
	}
}

// TestSecretWritesAcceptCompleteReceipts confirms both operations retain the
// one-time secret when the server provides its documented receipt.
func TestSecretWritesAcceptCompleteReceipts(t *testing.T) {
	result := `{"endpoint":{"id":"endpoint-123","url":"https://receiver.example.test/hook","events":[],"status":"active","signing_algorithm":"hmac-sha256-v2","payload_version":"v2","secret":"synthetic-webhook-secret"}}`
	create := endpointTestClient(t, http.StatusCreated, result)
	created, err := create.Create(t.Context(), CreateRequest{
		Name: "test", URL: "https://receiver.example.test/hook", Events: []string{"order.status_changed"},
	})
	if err != nil || created.Result.Endpoint.Secret == nil || *created.Result.Endpoint.Secret != "synthetic-webhook-secret" {
		t.Fatalf("valid webhook create receipt was lost: result=%#v, error=%v", created.Result, err)
	}

	rotate := endpointTestClient(t, http.StatusOK, result)
	rotated, err := rotate.RotateSecret(t.Context(), "endpoint-123")
	if err != nil || rotated.Result.Endpoint.Secret == nil || *rotated.Result.Endpoint.Secret != "synthetic-webhook-secret" {
		t.Fatalf("valid webhook rotate receipt was lost: result=%#v, error=%v", rotated.Result, err)
	}
}

// TestSecretReceiptsRedactDiagnostics verifies that ordinary formatting,
// structured logging and JSON cannot disclose a reusable signing secret.
// The explicit accessor still supplies the exact value for secure storage.
func TestSecretReceiptsRedactDiagnostics(t *testing.T) {
	const secret = "synthetic-webhook-secret-never-log"
	result := `{"endpoint":{"id":"endpoint-123","url":"https://receiver.example.test/hook","events":[],"status":"active","signing_algorithm":"hmac-sha256-v2","payload_version":"v2","secret":"` + secret + `"}}`
	operations := []struct {
		name   string
		status int
		call   func(context.Context, *Client) (api.Response[EndpointResult], error)
	}{
		{"create", http.StatusCreated, func(ctx context.Context, client *Client) (api.Response[EndpointResult], error) {
			return client.Create(ctx, CreateRequest{
				Name: "test", URL: "https://receiver.example.test/hook", Events: []string{"order.status_changed"},
			})
		}},
		{"rotate", http.StatusOK, func(ctx context.Context, client *Client) (api.Response[EndpointResult], error) {
			return client.RotateSecret(ctx, "endpoint-123")
		}},
	}

	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			client := endpointTestClient(t, operation.status, result)
			receipt, err := operation.call(t.Context(), client)
			if err != nil {
				t.Fatal(err)
			}
			if value, present := receipt.Result.Endpoint.SigningSecret(); !present || value != secret {
				t.Fatal("explicit accessor lost the one-time signing secret")
			}
			if receipt.Result.Endpoint.Secret == nil || *receipt.Result.Endpoint.Secret != secret {
				t.Fatal("existing typed secret field changed")
			}
			if receipt.RawResult != nil {
				t.Fatal("RawResult retained the unredacted one-time secret")
			}

			endpoint := receipt.Result.Endpoint
			jsonReceipt, err := json.Marshal(receipt)
			if err != nil {
				t.Fatal(err)
			}
			jsonReceiptPointer, err := json.Marshal(&receipt)
			if err != nil {
				t.Fatal(err)
			}
			jsonEndpoint, err := json.Marshal(endpoint)
			if err != nil {
				t.Fatal(err)
			}
			jsonEndpointPointer, err := json.Marshal(&endpoint)
			if err != nil {
				t.Fatal(err)
			}
			var logOutput bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logOutput, nil))
			logger.Info("webhook receipt", "receipt", receipt, "receipt_pointer", &receipt,
				"endpoint", endpoint, "endpoint_pointer", &endpoint)

			outputs := map[string]string{
				"fmt receipt":           fmt.Sprintf("%v", receipt),
				"fmt receipt fields":    fmt.Sprintf("%+v", receipt),
				"fmt receipt Go":        fmt.Sprintf("%#v", receipt),
				"fmt receipt pointer":   fmt.Sprintf("%#v", &receipt),
				"fmt endpoint":          fmt.Sprintf("%+v", endpoint),
				"fmt endpoint Go":       fmt.Sprintf("%#v", endpoint),
				"fmt endpoint pointer":  fmt.Sprintf("%#v", &endpoint),
				"JSON receipt":          string(jsonReceipt),
				"JSON receipt pointer":  string(jsonReceiptPointer),
				"JSON endpoint":         string(jsonEndpoint),
				"JSON endpoint pointer": string(jsonEndpointPointer),
				"slog":                  logOutput.String(),
			}
			for format, output := range outputs {
				if strings.Contains(output, secret) || !strings.Contains(output, "[redacted]") {
					t.Errorf("%s exposed the secret or omitted redaction: %s", format, output)
				}
			}
			if value, present := endpoint.SigningSecret(); !present || value != secret {
				t.Fatal("diagnostic formatting mutated the one-time secret")
			}
		})
	}
}

// TestMalformedSecretReceiptOmitsRawResult protects the error path when a
// broken server returns a signing secret without an endpoint identity.
func TestMalformedSecretReceiptOmitsRawResult(t *testing.T) {
	const secret = "synthetic-invalid-receipt-secret-never-log"
	result := `{"endpoint":{"secret":"` + secret + `"}}`
	client := endpointTestClient(t, http.StatusCreated, result)
	receipt, err := client.Create(t.Context(), CreateRequest{
		Name: "test", URL: "https://receiver.example.test/hook", Events: []string{"order.status_changed"},
	})
	if _, ok := errors.AsType[*api.ProtocolError](err); !ok {
		t.Fatalf("error = %#v, want ProtocolError", err)
	}
	if receipt.RawResult != nil {
		t.Fatal("malformed secret receipt retained raw result JSON")
	}
	encoded, marshalError := json.Marshal(receipt)
	if marshalError != nil {
		t.Fatal(marshalError)
	}
	for name, output := range map[string]string{
		"formatted response": fmt.Sprintf("%#v", receipt),
		"JSON response":      string(encoded),
		"formatted error":    fmt.Sprintf("%#v", err),
	} {
		if strings.Contains(output, secret) {
			t.Errorf("%s exposed a secret from the malformed receipt: %s", name, output)
		}
	}
}

// TestSigningSecretIsAbsentOnEndpointReads confirms that ordinary endpoint
// reads never claim to contain a one-time secret or expose raw destination JSON.
func TestSigningSecretIsAbsentOnEndpointReads(t *testing.T) {
	client := endpointTestClient(t, http.StatusOK, `{"endpoint":`+validEndpointJSON+`}`)
	response, err := client.Get(t.Context(), "endpoint-123")
	if err != nil {
		t.Fatal(err)
	}
	if secret, present := response.Result.Endpoint.SigningSecret(); present || secret != "" {
		t.Fatal("ordinary endpoint read unexpectedly exposed a signing secret")
	}
	if response.RawResult != nil {
		t.Fatal("ordinary endpoint read retained a potentially sensitive destination URL")
	}
}

// TestEndpointResponsesOmitReceiverURLFromDiagnostics exercises decoded HTTP
// responses, including lists whose original result JSON contains a URL query.
func TestEndpointResponsesOmitReceiverURLFromDiagnostics(t *testing.T) {
	const canary = "SYNTHETIC_ENDPOINT_RESPONSE_URL_TOKEN_NEVER_LOG"
	const destination = "https://receiver.example.test/hook?token=" + canary
	endpointJSON := `{"id":"endpoint-123","url":"` + destination + `","events":[],"status":"active","signing_algorithm":"hmac-sha256-v2","payload_version":"v2"}`

	t.Run("get", func(t *testing.T) {
		client := endpointTestClient(t, http.StatusOK, `{"endpoint":`+endpointJSON+`}`)
		response, err := client.Get(t.Context(), "endpoint-123")
		if err != nil {
			t.Fatal(err)
		}
		assertEndpointResponseURLRedacted(t, response, response.Result.Endpoint.URL, destination, canary)
	})
	t.Run("list", func(t *testing.T) {
		client := endpointTestClient(t, http.StatusOK, `{"endpoints":[`+endpointJSON+`],"events":[],"limits":{}}`)
		response, err := client.List(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(response.Result.Endpoints) != 1 {
			t.Fatal("webhook list lost the endpoint")
		}
		assertEndpointResponseURLRedacted(t, response, response.Result.Endpoints[0].URL, destination, canary)
	})
	t.Run("update", func(t *testing.T) {
		client := endpointTestClient(t, http.StatusOK, `{"endpoint":`+endpointJSON+`}`)
		response, err := client.Update(t.Context(), "endpoint-123", UpdateRequest{})
		if err != nil {
			t.Fatal(err)
		}
		assertEndpointResponseURLRedacted(t, response, response.Result.Endpoint.URL, destination, canary)
	})
}

// assertEndpointResponseURLRedacted checks explicit URL access and routine
// diagnostics for a typed endpoint-bearing response.
func assertEndpointResponseURLRedacted[T any](t *testing.T, response api.Response[T], actualURL, destination, canary string) {
	t.Helper()
	if actualURL != destination || response.RawResult != nil {
		t.Fatal("endpoint URL access changed or raw destination JSON was retained")
	}
	encodedValue, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	encodedPointer, err := json.Marshal(&response)
	if err != nil {
		t.Fatal(err)
	}
	var logOutput bytes.Buffer
	slog.New(slog.NewJSONHandler(&logOutput, nil)).Info("webhook response",
		"value", response, "pointer", &response)
	outputs := map[string]string{
		"JSON value":   string(encodedValue),
		"JSON pointer": string(encodedPointer),
		"slog":         logOutput.String(),
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d"} {
		outputs["fmt value "+verb] = fmt.Sprintf(verb, response)
		outputs["fmt pointer "+verb] = fmt.Sprintf(verb, &response)
	}
	for name, output := range outputs {
		if strings.Contains(output, canary) || strings.Contains(output, destination) {
			t.Errorf("%s exposed the receiver URL: %s", name, output)
		}
	}
}

// endpointTestClient serves one synthetic webhook response over the real HTTP
// executor so receipt validation includes envelope decoding and metadata.
func endpointTestClient(t *testing.T, status int, result string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"webhook-request","correlation_id":"webhook-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result)
		if err != nil {
			t.Errorf("write webhook receipt: %v", err)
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
