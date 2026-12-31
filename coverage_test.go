package exchanger_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// operationContract describes the expected HTTP request from the pinned API
// specification. Its path samples and signing rules are independent of the SDK.
type operationContract struct {
	Method         string         `json:"method"`
	Path           string         `json:"path"`
	SamplePath     string         `json:"sample_path"`
	PathParameters map[string]any `json:"path_parameters"`
	Signed         bool           `json:"signed"`
	ContentType    string         `json:"content_type"`
	BodyRequired   bool           `json:"body_required"`
	RequiresKey    bool           `json:"requires_key"`
}

// sdkMethod connects an operation ID to a resource field and its public Go
// method. Both names must resolve on a fully initialized client.
type sdkMethod struct {
	Service string `json:"service"`
	Method  string `json:"method"`
}

const fakeOperationKey = "sdk-operation-contract-01"

// TestOperationCoverage exercises every registered HTTP operation against a
// loopback server. A synthetic API error confirms the request reached the wire.
func TestOperationCoverage(t *testing.T) {
	var operations map[string]operationContract
	if err := json.Unmarshal(contractFixture(t, "operations.json"), &operations); err != nil {
		t.Fatal(err)
	}
	var methods map[string]sdkMethod
	if err := json.Unmarshal(contractFixture(t, "coverage.json"), &methods); err != nil {
		t.Fatal(err)
	}
	var pinned struct {
		Count            int    `json:"http_operations"`
		OperationsSHA256 string `json:"operations_sha256"`
	}
	if err := json.Unmarshal(contractFixture(t, "source.json"), &pinned); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(contractFixture(t, "operations.json"))
	if hex.EncodeToString(digest[:]) != pinned.OperationsSHA256 {
		t.Fatal("operation registry does not match its pinned checksum")
	}
	if pinned.Count <= 0 || len(operations) != pinned.Count || len(methods) != len(operations) {
		t.Fatalf("operation manifest has %d entries and SDK test has %d", len(operations), len(methods))
	}

	for operationID, operation := range operations {
		t.Run(operationID, func(t *testing.T) {
			binding, exists := methods[operationID]
			if !exists {
				t.Fatal("the operation has no public SDK method")
			}
			server := httptest.NewServer(http.HandlerFunc(func(output http.ResponseWriter, request *http.Request) {
				checkOperationRequest(t, request, operation)
				output.Header().Set("Content-Type", "application/json")
				output.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(output, `{"state":1,"code":422,"message":"Contract probe","error":{"code":"sdk_contract_probe","details":null},"meta":{"request_id":"req-1","correlation_id":"corr-1","timestamp":"2026-12-05T19:00:00Z"}}`)
			}))
			defer server.Close()

			client, err := exchanger.New(exchanger.Config{
				BaseURL:               server.URL,
				APIKey:                contractToken,
				Secret:                contractSecret,
				AllowInsecureLoopback: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			err = invokeOperation(t, client, binding, operation)
			var apiError *exchanger.APIError
			if !errors.As(err, &apiError) || apiError.Code != "sdk_contract_probe" {
				t.Fatalf("method did not return the wire response: %v", err)
			}
		})
	}
}

// checkOperationRequest verifies the HTTP method, path, content type and
// authentication policy. It reconstructs each signature from the exact bytes
// received.
func checkOperationRequest(t *testing.T, request *http.Request, operation operationContract) {
	t.Helper()
	if request.Method != operation.Method || request.URL.EscapedPath() != "/api/v3"+operation.SamplePath {
		t.Errorf("got %s %s; expected %s /api/v3%s",
			request.Method, request.URL.EscapedPath(), operation.Method, operation.SamplePath)
	}
	if request.Header.Get("Accept") != "application/json" {
		t.Error("missing JSON Accept header")
	}

	key := request.Header.Get("Idempotency-Key")
	if operation.RequiresKey && key != fakeOperationKey {
		t.Error("missing caller-owned idempotency key")
	}

	var signedBytes []byte
	switch {
	case operation.ContentType == "multipart/form-data":
		reader, err := request.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		part, err := reader.NextPart()
		if err != nil {
			t.Error(err)
			return
		}
		if part.FormName() != "file" || part.FileName() != "fixture.txt" {
			t.Error("multipart request must carry the supplied file")
		}
		signedBytes, err = io.ReadAll(part)
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := reader.NextPart(); err != io.EOF {
			t.Error("multipart request contained another part")
		}
	default:
		body, err := io.ReadAll(request.Body)
		if err != nil {
			t.Error(err)
			return
		}
		signedBytes = body
		if operation.ContentType == "application/json" && (operation.BodyRequired || len(body) != 0) {
			if !json.Valid(body) || !strings.HasPrefix(request.Header.Get("Content-Type"), "application/json") {
				t.Error("operation requires a JSON body")
			}
		}
		if operation.ContentType == "" && len(body) != 0 {
			t.Error("empty-body operation sent a body")
		}
	}

	if !operation.Signed {
		if request.Header.Get("Authorization") != "" || request.Header.Get("X-Api-Signature") != "" {
			t.Error("public request sent credentials")
		}
		return
	}
	timestamp := request.Header.Get("X-Api-Timestamp")
	nonce := request.Header.Get("X-Api-Nonce")
	if request.Header.Get("Authorization") != "Bearer "+contractToken ||
		request.Header.Get("X-Api-Signature-Version") != "v2" || timestamp == "" || nonce == "" {
		t.Error("private request omitted authentication headers")
	}
	digest := sha256.Sum256(signedBytes)
	canonical := strings.Join([]string{
		"v2", request.Method, request.URL.EscapedPath(), request.URL.RawQuery,
		hex.EncodeToString(digest[:]), timestamp, nonce, key,
	}, "\n")
	mac := hmac.New(sha256.New, []byte(contractSecret))
	mac.Write([]byte(canonical))
	if got, want := request.Header.Get("X-Api-Signature"), "sha256="+hex.EncodeToString(mac.Sum(nil)); got != want {
		t.Error("signature does not cover the transmitted request")
	}
}

// invokeOperation resolves a method from the coverage manifest and binds the
// path samples in URL order. The method receives the test's cancellation
// context.
func invokeOperation(t *testing.T, client *exchanger.Client, binding sdkMethod, operation operationContract) error {
	t.Helper()
	svc := reflect.ValueOf(client).Elem().FieldByName(binding.Service)
	if !svc.IsValid() || svc.IsNil() {
		t.Fatalf("service %s does not exist", binding.Service)
	}
	method := svc.MethodByName(binding.Method)
	if !method.IsValid() {
		t.Fatalf("method %s.%s does not exist", binding.Service, binding.Method)
	}
	values := []reflect.Value{reflect.ValueOf(t.Context())}
	remaining := operation.Path
	for {
		start := strings.IndexByte(remaining, '{')
		if start < 0 {
			break
		}
		end := strings.IndexByte(remaining[start:], '}') + start
		parameter := remaining[start+1 : end]
		values = append(values, operationValue(method.Type().In(len(values)), operation.PathParameters[parameter]))
		remaining = remaining[end+1:]
	}
	count := method.Type().NumIn()
	if method.Type().IsVariadic() {
		count--
	}
	for len(values) < count {
		index := len(values)
		typ := method.Type().In(index)
		var value any
		if operation.RequiresKey && index == count-1 && typ.Kind() == reflect.String {
			value = fakeOperationKey
		}
		values = append(values, operationValue(typ, value))
	}
	result := method.Call(values)
	if result[1].IsNil() {
		if result[0].IsNil() {
			t.Fatal("successful method returned no result")
		}
		meta := result[0].Elem().FieldByName("Meta").Interface().(exchanger.Metadata)
		if meta.RequestID != "contract" || meta.CorrelationID != "trace" {
			t.Fatal("successful method lost response metadata")
		}
		return nil
	}
	if !result[0].IsNil() {
		t.Fatal("method exposed partial data alongside an error")
	}
	return result[1].Interface().(error)
}

// operationValue supplies typed input for a loopback contract probe.
// Resource-specific samples satisfy local validation without relying on a live
// account.
func operationValue(typ reflect.Type, value any) reflect.Value {
	samples := []any{
		exchanger.Selector{RouteID: 101},
		exchanger.QuoteInput{RouteID: 101, Amount: "10.00"},
		exchanger.OrderInput{QuoteInput: exchanger.QuoteInput{RouteID: 101, Amount: "10.00"}},
		exchanger.PayoutInput{CurrencyID: 7, Wallet: "example-wallet"},
		exchanger.Upload{Filename: "fixture.txt", ContentType: "text/plain", Data: []byte("synthetic upload")},
		exchanger.ConfirmInput{Type: "paid"},
		exchanger.ReviewInput{Name: "Test", Text: "Sample", OrderID: "sample-order"},
		exchanger.UploadInput{Purpose: "identity_verification"},
		exchanger.VerificationQuery{RouteID: 101},
		exchanger.CardInput{Order: new("sample-order"), CardNumber: "1234", FileIntent: "70df4c90-2e0c-4f51-bf22-675fb00c6210"},
		exchanger.IdentityInput{Fields: exchanger.Fields{"name": json.RawMessage(`"Sample"`)}},
		exchanger.VerificationInput{Identity: &exchanger.IdentityInput{Fields: exchanger.Fields{"name": json.RawMessage(`"Sample"`)}}},
		exchanger.SubscriptionInput{Name: "Sample", URL: "https://example.com/hook", Events: []string{"api.test"}},
		exchanger.SubscriptionUpdate{Name: "Sample"},
	}
	for _, sample := range samples {
		if reflect.TypeOf(sample) == typ {
			return reflect.ValueOf(sample)
		}
	}
	out := reflect.New(typ).Elem()
	if value != nil {
		switch typ.Kind() {
		case reflect.Int64:
			out.SetInt(int64(value.(float64)))
		case reflect.String:
			out.SetString(fmt.Sprint(value))
		}
	}
	return out
}

const contractToken = "42|synthetic-ping-token"
const contractSecret = "sdk-unit-test-secret"

// contractFixture loads pinned wire expectations from disk independently of
// the Go definitions used to build actual requests.
func contractFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/contract/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// fixtureClient restricts network calls to a disposable loopback server.
// The supplied handler can inspect signed requests without real credentials.
func fixtureClient(t *testing.T, handler http.HandlerFunc) *exchanger.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client, err := exchanger.New(exchanger.Config{
		BaseURL:               server.URL,
		APIKey:                contractToken,
		Secret:                contractSecret,
		AllowInsecureLoopback: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}
