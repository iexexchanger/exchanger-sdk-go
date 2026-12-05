package exchanger_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/account"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
	"github.com/iexexchanger/exchanger-sdk-go/api/partner"
	"github.com/iexexchanger/exchanger-sdk-go/api/verification"
	"github.com/iexexchanger/exchanger-sdk-go/api/webhooks"
)

// TestRequestDiagnosticsRedactSensitiveFields checks ordinary direct and
// nested formatting without changing the exact JSON sent to the API.
func TestRequestDiagnosticsRedactSensitiveFields(t *testing.T) {
	marker := "SYNTHETIC_REQUEST_VALUE_NEVER_LOG"
	destination := "https://receiver.example.test/hook?token=" + marker
	requestCases := []struct {
		name     string
		value    any
		wireJSON bool
	}{
		{name: "query", value: api.Query{"email": marker}},
		{name: "request options", value: api.RequestOptions{IdempotencyKey: marker}},
		{name: "upload", value: api.Upload{Filename: marker, Content: []byte(marker)}},
		{name: "quote", value: exchange.QuoteRequest{PromoCode: marker}, wireJSON: true},
		{name: "order", value: exchange.OrderRequest{FromRequisite: marker}, wireJSON: true},
		{name: "confirmation", value: exchange.ConfirmRequest{IncomeCode: marker}, wireJSON: true},
		{name: "handover", value: exchange.HandoverSelection{Address: marker}, wireJSON: true},
		{name: "card", value: verification.CardRequest{CardNumber: marker}, wireJSON: true},
		{name: "identity", value: verification.IdentityRequest{Fields: map[string]any{"name": marker}}, wireJSON: true},
		{name: "order verification", value: verification.OrderRequest{
			Card: &verification.CardRequest{CardNumber: marker},
		}, wireJSON: true},
		{name: "upload intent", value: verification.UploadIntentRequest{ResourceID: &marker}, wireJSON: true},
		{name: "payout", value: partner.PayoutRequest{Wallet: marker}, wireJSON: true},
		{name: "webhook create", value: webhooks.CreateRequest{URL: destination}, wireJSON: true},
		{name: "webhook update", value: webhooks.UpdateRequest{URL: &destination}, wireJSON: true},
		{name: "webhook test", value: webhooks.TestRequest{
			Payload: json.RawMessage(`{"secret":"` + marker + `"}`),
		}, wireJSON: true},
		{name: "review", value: account.ReviewRequest{Text: marker}, wireJSON: true},
	}

	for _, testcase := range requestCases {
		t.Run(testcase.name, func(t *testing.T) {
			pointer := reflect.New(reflect.TypeOf(testcase.value))
			pointer.Elem().Set(reflect.ValueOf(testcase.value))
			for _, value := range []any{testcase.value, pointer.Interface()} {
				for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x"} {
					formatted := fmt.Sprintf(verb, value)
					if strings.Contains(formatted, marker) || !strings.Contains(formatted, "[redacted]") {
						t.Fatalf("%s diagnostic exposed a request field or lost redaction: %s", verb, formatted)
					}
				}
				if formatted := fmt.Sprintf("%p", pointer.Interface()); strings.Contains(formatted, marker) {
					t.Fatalf("pointer address exposed a request field: %s", formatted)
				}
			}
			nested := struct{ Request any }{Request: testcase.value}
			if formatted := fmt.Sprintf("%#v", nested); strings.Contains(formatted, marker) {
				t.Fatalf("nested Go-syntax diagnostic exposed a request field: %s", formatted)
			}
			goStringer, ok := testcase.value.(fmt.GoStringer)
			if !ok || strings.Contains(goStringer.GoString(), marker) {
				t.Fatal("GoString returned a request field")
			}
			var logOutput bytes.Buffer
			slog.New(slog.NewJSONHandler(&logOutput, nil)).Info("request", "value", testcase.value)
			if strings.Contains(logOutput.String(), marker) || !strings.Contains(logOutput.String(), "[redacted]") {
				t.Fatalf("structured diagnostic exposed a request field: %s", logOutput.String())
			}

			if testcase.wireJSON {
				wire, err := json.Marshal(testcase.value)
				if err != nil || !bytes.Contains(wire, []byte(marker)) {
					t.Fatalf("request JSON lost its exact wire value: %s, error=%v", wire, err)
				}
			}
		})
	}

	orderJSON, err := (exchange.OrderRequest{FromRequisite: marker}).JSON()
	if err != nil || !bytes.Contains(orderJSON, []byte(marker)) {
		t.Fatalf("order recovery JSON lost the exact requisite: %s, error=%v", orderJSON, err)
	}
}

// TestNonBodyInputJSONDiagnosticsRedact verifies that generic JSON logging
// cannot serialize URL filters, header values, or base64-encoded upload bytes.
func TestNonBodyInputJSONDiagnosticsRedact(t *testing.T) {
	const marker = "SYNTHETIC_NON_BODY_INPUT_NEVER_LOG"
	binaryContent := append([]byte{0x00, 0xff, 0x80}, []byte(marker)...)
	file := api.Upload{
		Filename: marker, ContentType: "application/octet-stream", Content: binaryContent,
	}
	for _, testcase := range []struct {
		name  string
		value any
	}{
		{name: "query", value: api.Query{"filter": map[string]string{"email": marker}}},
		{name: "request options", value: api.RequestOptions{
			CorrelationID: marker, IdempotencyKey: marker,
		}},
		{name: "upload", value: file},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			pointer := reflect.New(reflect.TypeOf(testcase.value))
			pointer.Elem().Set(reflect.ValueOf(testcase.value))
			for _, value := range []any{testcase.value, pointer.Interface()} {
				for _, candidate := range []any{value, struct{ Input any }{Input: value}} {
					encoded, err := json.Marshal(candidate)
					if err != nil || !bytes.Contains(encoded, []byte("[redacted]")) ||
						bytes.Contains(encoded, []byte(marker)) ||
						bytes.Contains(encoded, []byte(base64.StdEncoding.EncodeToString(binaryContent))) {
						t.Fatalf("JSON diagnostic = %s, error = %v, want redaction", encoded, err)
					}
				}
			}
		})
	}
	if !bytes.Equal(file.Content, binaryContent) {
		t.Fatal("JSON diagnostics mutated multipart upload content")
	}
}
