package platform

import (
	"context"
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

// TestPlatformReadsRejectIncompleteResults confirms every platform operation
// rejects an empty successful result without dropping the response metadata.
func TestPlatformReadsRejectIncompleteResults(t *testing.T) {
	operations := []struct {
		name   string
		reason string
		call   func(context.Context, *Client) error
	}{
		{"public contracts", "invalid contracts result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicContracts(ctx)
			return err
		}},
		{"public contract", "invalid contract result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicContract(ctx, "success-envelope")
			return err
		}},
		{"public schemas", "invalid schemas result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicSchemas(ctx)
			return err
		}},
		{"public schema", "invalid schema result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicSchema(ctx, "success-envelope.v1")
			return err
		}},
		{"private contracts", "invalid contracts result", func(ctx context.Context, client *Client) error {
			_, err := client.Contracts(ctx)
			return err
		}},
		{"private contract", "invalid contract result", func(ctx context.Context, client *Client) error {
			_, err := client.Contract(ctx, "success-envelope")
			return err
		}},
		{"private schemas", "invalid schemas result", func(ctx context.Context, client *Client) error {
			_, err := client.Schemas(ctx)
			return err
		}},
		{"private schema", "invalid schema result", func(ctx context.Context, client *Client) error {
			_, err := client.Schema(ctx, "success-envelope.v1")
			return err
		}},
		{"scopes", "invalid scopes result", func(ctx context.Context, client *Client) error {
			_, err := client.Scopes(ctx)
			return err
		}},
		{"usage", "invalid usage result", func(ctx context.Context, client *Client) error {
			_, err := client.Usage(ctx)
			return err
		}},
		{"client health", "invalid client health result", func(ctx context.Context, client *Client) error {
			_, err := client.ClientHealth(ctx)
			return err
		}},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			client := platformTestClient(t, `{}`)
			err := operation.call(t.Context(), client)
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != operation.reason ||
				protocolError.Metadata.HTTPStatus != http.StatusOK ||
				protocolError.Metadata.RequestID != "platform-request" {
				t.Fatalf("error = %#v, want %s with HTTP metadata", err, operation.reason)
			}
		})
	}
}

// TestPlatformReadsRejectMalformedMembers checks fields whose zero values can
// otherwise hide omitted objects, false flags or zero usage counters.
func TestPlatformReadsRejectMalformedMembers(t *testing.T) {
	tests := []struct {
		name   string
		result string
		reason string
		call   func(context.Context, *Client) error
	}{
		{"incomplete contract member", `{"contracts":[{}]}`, "invalid contracts result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicContracts(ctx)
			return err
		}},
		{"contract without arrays", `{"contract":{"key":"k","version":"v","title":"t","status":"current","stability":"stable","description":"d"}}`, "invalid contract result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicContract(ctx, "k")
			return err
		}},
		{"incomplete schema catalog member", `{"schemas":[{}]}`, "invalid schemas result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicSchemas(ctx)
			return err
		}},
		{"null JSON Schema", `{"schema":null}`, "invalid schema result", func(ctx context.Context, client *Client) error {
			_, err := client.PublicSchema(ctx, "k")
			return err
		}},
		{"scope missing false flag", `{"scopes":[{"scope":"public-api:client:read","group":"client","title":"Profile","description":"","risk":"low","endpoints":[]}]}`, "invalid scopes result", func(ctx context.Context, client *Client) error {
			_, err := client.Scopes(ctx)
			return err
		}},
		{"usage missing zero counter", `{"api_token":{"id":1,"name":"test","status":"active","plan":"default","billable":false},"quota":{"day":{"limit":null,"used":0,"remaining":null,"resets_at":"tomorrow"},"month":{"limit":null,"used":0,"remaining":null,"resets_at":"next month"}},"billing":{"currency":"USD","unit_price":"0","billable_units":0,"estimated_amount":"0"},"usage":{"hour":{"errors":0,"billable_units":0,"total_duration_ms":0},"day":{"requests":0,"errors":0,"billable_units":0,"total_duration_ms":0},"month":{"requests":0,"errors":0,"billable_units":0,"total_duration_ms":0}}}`, "invalid usage result", func(ctx context.Context, client *Client) error {
			_, err := client.Usage(ctx)
			return err
		}},
		{"health missing nullable field", `{"health":{"version":"client-health-v1","status":"blocked","client":{},"token":null,"quota":null,"webhooks":{},"contracts":{},"time":"2026-12-05T16:13:12Z"}}`, "invalid client health result", func(ctx context.Context, client *Client) error {
			_, err := client.ClientHealth(ctx)
			return err
		}},
	}
	for _, testcase := range tests {
		t.Run(testcase.name, func(t *testing.T) {
			client := platformTestClient(t, testcase.result)
			err := testcase.call(t.Context(), client)
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != testcase.reason ||
				protocolError.Metadata.RequestID != "platform-request" {
				t.Fatalf("error = %#v, want %s", err, testcase.reason)
			}
		})
	}
}

// TestPlatformReadsPreserveValidEmptyAndNullableValues exercises the documented
// empty registries, open schema documents and null token health projections.
func TestPlatformReadsPreserveValidEmptyAndNullableValues(t *testing.T) {
	tests := []struct {
		name   string
		result string
		call   func(context.Context, *Client) error
	}{
		{"empty contracts", `{"contracts":[]}`, func(ctx context.Context, client *Client) error {
			_, err := client.PublicContracts(ctx)
			return err
		}},
		{"complete contract", `{"contract":{"key":"success-envelope","version":"api-envelope-v1","title":"Success envelope","status":"current","stability":"stable","description":"Envelope","headers":[],"schemas":[]}}`, func(ctx context.Context, client *Client) error {
			_, err := client.Contract(ctx, "success-envelope")
			return err
		}},
		{"empty schemas", `{"schemas":[]}`, func(ctx context.Context, client *Client) error {
			_, err := client.PublicSchemas(ctx)
			return err
		}},
		{"complete schema item", `{"schemas":[{"key":"success-envelope.v1","title":"Envelope","version":"api-envelope-v1","contract":"success-envelope","content_type":"application/json","endpoint":"/api/v3/public/schemas/success-envelope.v1"}]}`, func(ctx context.Context, client *Client) error {
			_, err := client.Schemas(ctx)
			return err
		}},
		{"empty JSON Schema", `{"schema":{}}`, func(ctx context.Context, client *Client) error {
			_, err := client.Schema(ctx, "success-envelope.v1")
			return err
		}},
		{"empty scopes", `{"scopes":[]}`, func(ctx context.Context, client *Client) error {
			_, err := client.Scopes(ctx)
			return err
		}},
		{"scope with false grantability", `{"scopes":[{"scope":"public-api:client:read","group":"client","title":"Profile","description":"","risk":"low","grantable":false,"endpoints":[]}]}`, func(ctx context.Context, client *Client) error {
			_, err := client.Scopes(ctx)
			return err
		}},
		{"usage without token", `{"api_token":null,"quota":null,"billing":null,"usage":[]}`, func(ctx context.Context, client *Client) error {
			_, err := client.Usage(ctx)
			return err
		}},
		{"zero usage with token", `{"api_token":{"id":1,"name":"test","status":"active","plan":"default","billable":false},"quota":{"day":{"limit":null,"used":0,"remaining":null,"resets_at":"2026-12-06T00:00:00Z"},"month":{"limit":null,"used":0,"remaining":null,"resets_at":"2027-01-01T00:00:00Z"}},"billing":{"currency":"USD","unit_price":"0","billable_units":0,"estimated_amount":"0"},"usage":{"hour":{"requests":0,"errors":0,"billable_units":0,"total_duration_ms":0},"day":{"requests":0,"errors":0,"billable_units":0,"total_duration_ms":0},"month":{"requests":0,"errors":0,"billable_units":0,"total_duration_ms":0}}}`, func(ctx context.Context, client *Client) error {
			_, err := client.Usage(ctx)
			return err
		}},
		{"health with null projections", `{"health":{"version":"client-health-v1","status":"blocked","client":{},"token":null,"quota":null,"security":null,"webhooks":{},"contracts":{},"time":"2026-12-05T16:13:12Z"}}`, func(ctx context.Context, client *Client) error {
			_, err := client.ClientHealth(ctx)
			return err
		}},
	}
	for _, testcase := range tests {
		t.Run(testcase.name, func(t *testing.T) {
			client := platformTestClient(t, testcase.result)
			if err := testcase.call(t.Context(), client); err != nil {
				t.Fatalf("valid platform result was rejected: %v", err)
			}
		})
	}
}

// platformTestClient serves one synthetic v3 response through the actual HTTP
// executor so tests cover envelope parsing, signatures and response metadata.
func platformTestClient(t *testing.T, result string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"platform-request","correlation_id":"platform-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result)
		if err != nil {
			t.Errorf("write platform response: %v", err)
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
