package verification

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

// TestVerificationMethodsRejectEmptySuccess verifies that each typed operation
// rejects a 2xx envelope without the resource promised by its contract.
func TestVerificationMethodsRejectEmptySuccess(t *testing.T) {
	file := api.Upload{Filename: "proof.png", ContentType: "image/png", Content: []byte("synthetic-proof")}
	operations := []struct {
		name   string
		reason string
		call   func(context.Context, *Client) error
	}{
		{"create upload intent", "invalid upload intent result", func(ctx context.Context, client *Client) error {
			_, err := client.CreateUploadIntent(ctx, UploadIntentRequest{Purpose: "identity_verification"})
			return err
		}},
		{"read upload intent", "invalid upload intent result", func(ctx context.Context, client *Client) error {
			_, err := client.UploadIntent(ctx, "intent-123")
			return err
		}},
		{"commit upload intent", "invalid upload intent result", func(ctx context.Context, client *Client) error {
			_, err := client.CommitUploadIntent(ctx, "intent-123", file)
			return err
		}},
		{"identity requirements", "invalid identity requirements result", func(ctx context.Context, client *Client) error {
			_, err := client.IdentityRequirements(ctx)
			return err
		}},
		{"create identity", "invalid identity verification result", func(ctx context.Context, client *Client) error {
			_, err := client.CreateIdentity(ctx, IdentityRequest{})
			return err
		}},
		{"read identity", "invalid identity verification result", func(ctx context.Context, client *Client) error {
			_, err := client.Identity(ctx, "identity-123")
			return err
		}},
		{"identity actions", "invalid verification actions result", func(ctx context.Context, client *Client) error {
			_, err := client.IdentityActions(ctx, "identity-123")
			return err
		}},
		{"create card", "invalid card verification result", func(ctx context.Context, client *Client) error {
			_, err := client.CreateCard(ctx, CardRequest{})
			return err
		}},
		{"read card", "invalid card verification result", func(ctx context.Context, client *Client) error {
			_, err := client.Card(ctx, "card-123")
			return err
		}},
		{"card actions", "invalid verification actions result", func(ctx context.Context, client *Client) error {
			_, err := client.CardActions(ctx, "card-123")
			return err
		}},
		{"route requirements", "invalid verification requirements result", func(ctx context.Context, client *Client) error {
			_, err := client.Requirements(ctx, nil)
			return err
		}},
		{"order requirements", "invalid verification requirements result", func(ctx context.Context, client *Client) error {
			_, err := client.OrderRequirements(ctx, "order-123")
			return err
		}},
		{"submit order checks", "invalid order verification result", func(ctx context.Context, client *Client) error {
			_, err := client.SubmitOrder(ctx, "order-123", OrderRequest{})
			return err
		}},
	}
	for _, operation := range operations {
		t.Run(operation.name, func(t *testing.T) {
			client := verificationTestClient(t, `{}`)
			err := operation.call(t.Context(), client)
			protocolError, ok := errors.AsType[*api.ProtocolError](err)
			if !ok || protocolError.Reason != operation.reason ||
				protocolError.Metadata.HTTPStatus != http.StatusOK ||
				protocolError.Metadata.RequestID != "verification-request" {
				t.Fatalf("error = %#v, want %q with response metadata", err, operation.reason)
			}
		})
	}
}

// TestVerificationValidationKeepsDocumentedEmptyValues exercises legitimate
// zero upload limits, nullable references, false decisions and empty checks.
func TestVerificationValidationKeepsDocumentedEmptyValues(t *testing.T) {
	tests := []struct {
		name   string
		result string
		call   func(context.Context, *Client) error
	}{
		{"disabled upload limit", `{"upload_intent":{"id":1,"uuid":"intent-123","purpose":"identity_verification","status":"pending","allowed_extensions":[],"max_bytes":0}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.UploadIntent(ctx, "intent-123")
				return err
			}},
		{"legacy identity UUID", `{"verification":{"id":2,"uuid":null,"purpose":"identity_verification","status":{"key":"pending"}}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.Identity(ctx, "2")
				return err
			}},
		{"card nullable references", `{"verification":{"id":3,"uuid":null,"card_mask":"**** 1234","status":{"key":"pending"},"file":{},"additional_files":[]}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.Card(ctx, "3")
				return err
			}},
		{"historical empty card mask", `{"verification":{"id":3,"uuid":null,"card_mask":"","status":{"key":"pending"},"file":{},"additional_files":[]}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.Card(ctx, "3")
				return err
			}},
		{"false actions", `{"actions":{"status":{"key":"pending"},"allowed_actions":{"wait_review":{"allowed":false},"resubmit_after_reject":{"allowed":false}}}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.CardActions(ctx, "3")
				return err
			}},
		{"unavailable identity form", `{"requirements":{"mode":"unavailable","current":{"key":"not_submitted"},"form":null,"handoff_url":null}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.IdentityRequirements(ctx)
				return err
			}},
		{"nonrequired route checks", `{"requirements":{"route_id":7,"identity":{"required":false,"current":{"key":"not_submitted"}},"card":{"required":false,"current":{"key":"not_submitted"}}}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.Requirements(ctx, nil)
				return err
			}},
		{"empty submitted checks", `{"submitted":[],"requirements":{"order":{"id":7},"identity":{"current":{"key":"not_submitted"}},"card":{"current":{"key":"not_submitted"}}}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.SubmitOrder(ctx, "order-123", OrderRequest{})
				return err
			}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := verificationTestClient(t, test.result)
			if err := test.call(t.Context(), client); err != nil {
				t.Fatalf("valid verification result was rejected: %v", err)
			}
		})
	}
}

// TestVerificationValidationRejectsMissingDecisionFields distinguishes
// omitted required values from meaningful false and empty array values.
func TestVerificationValidationRejectsMissingDecisionFields(t *testing.T) {
	tests := []struct {
		name   string
		result string
		call   func(context.Context, *Client) error
	}{
		{"missing action boolean", `{"actions":{"status":{"key":"pending"},"allowed_actions":{"wait_review":{},"resubmit_after_reject":{"allowed":false}}}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.IdentityActions(ctx, "identity-123")
				return err
			}},
		{"missing route identity", `{"requirements":{"identity":{"current":{"key":"not_submitted"}},"card":{"current":{"key":"not_submitted"}}}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.Requirements(ctx, nil)
				return err
			}},
		{"missing submitted wrapper", `{"requirements":{"order":{"id":7},"identity":{"current":{"key":"not_submitted"}},"card":{"current":{"key":"not_submitted"}}}}`,
			func(ctx context.Context, client *Client) error {
				_, err := client.SubmitOrder(ctx, "order-123", OrderRequest{})
				return err
			}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := verificationTestClient(t, test.result)
			if err := test.call(t.Context(), client); err == nil {
				t.Fatal("malformed verification success was accepted")
			}
		})
	}
}

// verificationTestClient sends one response through the real signed executor
// so these tests cover envelope decoding and error metadata together.
func verificationTestClient(t *testing.T, result string) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, err := fmt.Fprintf(writer, `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"verification-request","correlation_id":"verification-correlation","timestamp":"2026-12-05T16:13:12Z"}}`, result)
		if err != nil {
			t.Errorf("write verification response: %v", err)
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
