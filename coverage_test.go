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
	"reflect"
	"strconv"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// operationContract records the independent wire expectations pinned from OpenAPI.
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

// sdkMethod identifies a method on one of the SDK's public service objects.
type sdkMethod struct {
	Service string `json:"service"`
	Method  string `json:"method"`
}

const fakeOperationKey = "sdk-operation-contract-01"

// TestOperationCoverage checks the outgoing request of every public operation.
func TestOperationCoverage(t *testing.T) {
	var operations map[string]operationContract
	if err := json.Unmarshal(readFixture(t, "operations.json"), &operations); err != nil {
		t.Fatal(err)
	}
	var methods map[string]sdkMethod
	if err := json.Unmarshal(readFixture(t, "coverage.json"), &methods); err != nil {
		t.Fatal(err)
	}
	var pinned struct {
		OperationsSHA256 string `json:"operations_sha256"`
	}
	if err := json.Unmarshal(readFixture(t, "source.json"), &pinned); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(readFixture(t, "operations.json"))
	if hex.EncodeToString(digest[:]) != pinned.OperationsSHA256 {
		t.Fatal("operation registry does not match its pinned checksum")
	}
	if len(operations) != 79 || len(methods) != len(operations) {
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
				_, _ = io.WriteString(output, `{"state":1,"code":422,"message":"Contract probe","error":{"code":"sdk_contract_probe"},"meta":{"request_id":"req-1","correlation_id":"corr-1","timestamp":"2026-12-05T19:00:00Z"}}`)
			}))
			defer server.Close()

			client, err := exchanger.New(exchanger.Config{
				Origin: server.URL, BearerToken: fixtureToken, HMACSecret: fixtureSecret,
				AllowInsecureLoopback: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			err = invokeOperation(t, client, binding, operation)
			var apiError *api.APIError
			if !errors.As(err, &apiError) || apiError.Code != "sdk_contract_probe" {
				t.Fatalf("method did not return the wire response: %v", err)
			}
		})
	}
}

// checkOperationRequest verifies the HTTP request and independently verifies its HMAC.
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
	if request.Header.Get("Authorization") != "Bearer "+fixtureToken ||
		request.Header.Get("X-Api-Signature-Version") != "v2" || timestamp == "" || nonce == "" {
		t.Error("private request omitted authentication headers")
	}
	digest := sha256.Sum256(signedBytes)
	canonical := strings.Join([]string{
		"v2", request.Method, request.URL.EscapedPath(), request.URL.RawQuery,
		hex.EncodeToString(digest[:]), timestamp, nonce, key,
	}, "\n")
	mac := hmac.New(sha256.New, []byte(fixtureSecret))
	mac.Write([]byte(canonical))
	if got, want := request.Header.Get("X-Api-Signature"), "sha256="+hex.EncodeToString(mac.Sum(nil)); got != want {
		t.Error("signature does not cover the transmitted request")
	}
}

// invokeOperation calls the public service method using the manifest's path samples.
func invokeOperation(t *testing.T, client *exchanger.Client, binding sdkMethod, operation operationContract) error {
	t.Helper()
	svc := reflect.ValueOf(client).MethodByName(binding.Service)
	if !svc.IsValid() {
		t.Fatalf("service %s does not exist", binding.Service)
	}
	method := svc.Call(nil)[0].MethodByName(binding.Method)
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
		return nil
	}
	return result[1].Interface().(error)
}

// operationValue supplies minimal request input for the transport probe.
func operationValue(typ reflect.Type, value any) reflect.Value {
	if typ == reflect.TypeFor[api.Upload]() {
		return reflect.ValueOf(api.Upload{Filename: "fixture.txt", ContentType: "text/plain", Content: []byte("synthetic upload")})
	}
	if typ == reflect.TypeFor[api.RequestOptions]() {
		return reflect.Zero(typ)
	}
	if typ.Kind() == reflect.Pointer {
		pointer := reflect.New(typ.Elem())
		pointer.Elem().Set(operationValue(typ.Elem(), value))
		return pointer
	}
	output := reflect.New(typ).Elem()
	switch typ.Kind() {
	case reflect.String:
		sample := "sdk-fixture"
		if value != nil {
			sample = fmt.Sprint(value)
		}
		output.SetString(sample)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		sample := int64(101)
		if value != nil {
			if n, err := strconv.ParseInt(fmt.Sprint(value), 10, 64); err == nil {
				sample = n
			}
		}
		output.SetInt(sample)
	case reflect.Struct:
		for index := range output.NumField() {
			field := output.Field(index)
			if !field.CanSet() {
				continue
			}
			name := strings.Split(typ.Field(index).Tag.Get("json"), ",")[0]
			switch name {
			case "amount", "receive_amount":
				if field.Kind() == reflect.String || (field.Kind() == reflect.Pointer && field.Type().Elem().Kind() == reflect.String) {
					field.Set(operationValue(field.Type(), "10"))
				}
			case "route_id", "currency_id":
				if field.Kind() >= reflect.Int && field.Kind() <= reflect.Int64 {
					field.SetInt(101)
				}
			}
		}
	case reflect.Map:
		output.Set(reflect.MakeMap(typ))
	}
	return output
}
