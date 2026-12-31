package exchanger_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestRouteFieldKey keeps the field used by checkout separate from server
// metadata. A form built from typed fields must never suggest a spelling
// that the order serializer will refuse.
func TestRouteFieldKey(t *testing.T) {
	const body = `{"key":"amount","required":true,"type":"decimal","source":"amount","aliases":["income_amount"]}`
	var field exchanger.RouteCapabilityField
	if err := json.Unmarshal([]byte(body), &field); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(field)
	if err != nil {
		t.Fatal(err)
	}
	if field.Key != "amount" || strings.Contains(string(encoded), "income_amount") {
		t.Fatal("expected only the current request key in the typed field")
	}
}

// writeResult supplies a synthetic API envelope with a known request ID.
// Keep the result fragment untouched to exercise exact JSON replay.
func writeResult(t *testing.T, w http.ResponseWriter, code int, result string) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	const envelope = `{"state":0,"message":"OK","result":%s,"meta":{"request_id":"contract","correlation_id":"trace","timestamp":"2026-10-01T00:00:00Z"}}`
	if _, err := fmt.Fprintf(w, envelope, result); err != nil {
		t.Error(err)
	}
}

// resultFixtures loads the complete responses used for the public method
// probes. Malformed cases start with these same examples and change a single
// decision or identifier so another missing property cannot mask a failure.
func resultFixtures(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	var results map[string]json.RawMessage
	fixture, err := os.ReadFile("testdata/results.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fixture, &results); err != nil {
		t.Fatal(err)
	}
	return results
}

// TestResourceResults sends the same public methods through successful and
// malformed envelopes. No operation may publish an empty resource as a valid
// outcome or drop the server trace when rejecting an invalid result.
func TestResourceResults(t *testing.T) {
	var operations map[string]operationContract
	var methods map[string]sdkMethod
	results := resultFixtures(t)
	if err := json.Unmarshal(contractFixture(t, "operations.json"), &operations); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(contractFixture(t, "coverage.json"), &methods); err != nil {
		t.Fatal(err)
	}
	if len(operations) != len(results) {
		t.Fatal("missing operation result examples")
	}
	for id, method := range methods {
		name := method.Service + "." + method.Method
		t.Run(name, func(t *testing.T) {
			result := results[name]
			if len(result) == 0 {
				t.Fatal("missing result example")
			}
			valid := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 200, string(result)) })
			if err := invokeOperation(t, valid, method, operations[id]); err != nil {
				t.Fatal(err)
			}
			invalid := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 200, `{}`) })
			err := invokeOperation(t, invalid, method, operations[id])
			var protocol *exchanger.ProtocolError
			if !errors.As(err, &protocol) || protocol.Meta.RequestID != "contract" || protocol.Meta.HTTPStatus != 200 {
				t.Fatalf("invalid result lost its error or request metadata: %v", err)
			}
		})
	}
}

// TestIncompleteProjections removes individual decision fields from otherwise
// successful objects. The public error must keep the trace ID even when the
// invalid fragment occurs inside the second item of a list.
func TestIncompleteProjections(t *testing.T) {
	var operations map[string]operationContract
	var methods map[string]sdkMethod
	if err := json.Unmarshal(contractFixture(t, "operations.json"), &operations); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(contractFixture(t, "coverage.json"), &methods); err != nil {
		t.Fatal(err)
	}
	results := resultFixtures(t)
	change := func(operation, original, altered string) string {
		t.Helper()
		source := string(results[operation])
		mutated := strings.ReplaceAll(source, original, altered)
		if source == mutated || !json.Valid([]byte(mutated)) {
			t.Fatalf("invalid response mutation for %s", operation)
		}
		return mutated
	}
	invalid := map[string][]string{
		"System.Check":             {`{"status":"ok","time":"now"}`},
		"System.Scopes":            {`{"scopes":[{"scope":"read","group":"client","title":"test","description":"","risk":"low","endpoints":[]}]}`},
		"System.Usage":             {`{"api_token":null,"quota":null,"billing":{"currency":"USD","unit_price":"0","estimated_amount":"0"},"usage":[]}`},
		"System.Health":            {`{"health":{"version":"v1","status":"ok","client":{},"quota":null,"token":null,"webhooks":{},"contracts":{},"time":"now"}}`},
		"Registry.PublicContracts": {`{"contracts":[{}]}`},
		"Registry.Schemas":         {`{"schemas":[null]}`},
		"Registry.Schema":          {`{"schema":null}`},
		"Catalog.Route": {
			`{"id":0}`, `{"id":102}`,
			change("Catalog.Route", `"default": "floating"`, `"default": "0"`),
			change("Catalog.Route", `"selectable": true`, `"selectable": false`),
			change("Catalog.Route", `"selectable": true`, `"selectable": null`),
			change("Catalog.Route", `"course": "220.4",`, ""),
			change("Catalog.Route", `"modes":`, `"missing":`),
			change("Catalog.Route", `"fixed":`, `"0":`),
			change("Catalog.Route", `"fee": null,`, ""),
			change("Catalog.Route", `"fee": "+10%"`, `"fee": 10`),
			change("Catalog.Route", `"is_displayed": false`, `"is_displayed": null`),
		},
		"Catalog.Routes": {
			`[{"id":42},{}]`,
			change("Catalog.Routes", `"modes": {}`, `"modes": []`),
			change("Catalog.Routes", `"modes": {}`, `"modes": null`),
			change("Catalog.Routes", `"selectable": false`, `"selectable": true`),
		},
		"Catalog.PaymentSystems": {`[{"id":1,"type":"currency"}]`},
		"Catalog.Capabilities": {
			`{"capabilities":{"version":"v1","route_id":101,"status":{},"actions":{},"amounts":{},"fields":[],"endpoints":{},"snapshot":{}}}`,
			change("Catalog.Capabilities", `"description": "Choose a rate"`, `"description": 1`),
			change("Catalog.Capabilities", `"version": "operation-v5"`, `"version": ""`),
			change("Catalog.Capabilities", `"id": 101`, `"id": 102`),
			change("Catalog.Capabilities", "101", "102"),
			change("Catalog.Capabilities", `"operation_contract":`, `"operation_contract": null, "other":`),
		},
		"Catalog.Resolve": {
			change("Catalog.Resolve", "101", "102"),
			change("Catalog.Resolve", `"operation": {}`, `"operation": null`),
			change("Catalog.Resolve", `"version": "operation-v5"`, `"version": ""`),
			change("Catalog.Resolve", `"operation": {},`, ""),
			change("Catalog.Resolve", `"contract":`, `"other":`),
			change("Catalog.Resolve", `"amount_side": "give"`, `"amount_side": "receive"`),
			change("Catalog.Resolve", `"currency_fields":`, `"currency_fields": null, "replaced":`),
		},
		"Exchange.Submit": {
			change("Exchange.Submit", `"id": 1,`, ""),
			change("Exchange.Submit", `"public_id": "sample",`, ""),
			change("Exchange.Submit", `"is_final": false,`, ""),
			change("Exchange.Submit", `"give": "10.00"`, `"give": null`),
		},
		"Exchange.Quote": {
			change("Exchange.Quote", "101", "102"),
			change("Exchange.Quote", `"selected": "fixed"`, `"selected": "1"`),
			change("Exchange.Quote", `"selected": null`, `"selected": "daily"`),
			change("Exchange.Quote", `"value": "220.4000"`, `"value": 220.4`),
			change("Exchange.Quote", `"display": "1:223"`, `"display": null`),
			change("Exchange.Quote", `"floating":`, `"variable":`),
			change("Exchange.Quote", `"modes":`, `"unknown":`),
		},
		"Exchange.Preflight": {
			change("Exchange.Preflight", "101", "102"),
			change("Exchange.Preflight", `"modes": {}`, `"modes": []`),
			change("Exchange.Preflight", `"amounts":`, `"base_rate": {"modes":[]}, "amounts":`),
			change("Exchange.Preflight", `"amounts":`, `"base_rate": {}, "amounts":`),
			change("Exchange.Preflight", `"modes": {}`, `"modes": {"fixed":{"value":"1","display":"1:1"}}`),
		},
		"Exchange.Simulate": {
			change("Exchange.Simulate", "101", "102"),
			change("Exchange.Simulate", `"modes": {}`, `"modes": null`),
			change("Exchange.Simulate", `"will_create_order": false`, `"will_create_order": true`),
			change("Exchange.Simulate", `"checks":`, `"omitted":`),
			change("Exchange.Simulate", `"give": "0.50"`, `"give": null`),
		},
		"Orders.Actions": {`{"actions":{"status":{"id":2,"key":"paid"},"transitions":[],"requirements":{}}}`},
		"Orders.Find":    {change("Orders.Find", `"is_problem": false`, `"is_problem": null`)},
		"Orders.Summary": {change("Orders.Summary", `"is_payment_flow": false,`, "")},
		"History.List": {
			change("History.List", `"receive": "20.00"`, `"receive": ""`),
			`[{"id":1,"public_id":"first",` + sampleOrderTerms + `},{"id":2}]`,
		},
		"History.Statuses": {`{"statuses":[{"id":99}]}`, `{"statuses":null}`},
		"Payments.Status": {
			change("Payments.Status", `"provider_confirmed": false`, `"provider_confirmed": null`),
			change("Payments.Status", `"provider_confirmed": false`, `"provider_confirmed": true`),
			change("Payments.Status", `"provider_confirmed_at": null`, `"provider_confirmed_at": "2026-07-15T10:45:00Z"`),
			change("Payments.Status", `"current_status": null,`, ""),
		},
		"Payments.Instructions":  {`{"payment_instructions":{"tracking_id":"","status":"pending","mode":"none","payment_expires_at":null,"amount":"0","currency":null,"network":null}}`},
		"Payments.Receipts":      {`{"receipts":[]}`, `{"receipts":[{}],"next_after_id":null}`, `{"receipts":[],"next_after_id":-1}`},
		"Payments.AttachReceipt": {`{"receipt":{"id":0}}`},
		"Account.Reviews":        {`[{"id":1,"status":{"id":0,"name":"review"}},{}]`},
		"Account.Profile":        {`{"id":1,"balance":{"available":"0","currency":"USD"}}`},
		"Partners.Referrals":     {`[{"id":8,"client":{"name":"x"},"orders":{"total":0,"completed":0}}]`},
		"Partners.Exchanges":     {`[{"id":8,"status":"ok","bonus":{"percent":"0"}}]`},
		"Payouts.Get": {
			change("Payouts.Get", `"confirmation_required": false`, `"confirmation_required": null`),
			change("Payouts.Get", `"id": 101`, `"id": 102`),
		},
		"Payouts.Preview": {change("Payouts.Preview", `"id": 7`, `"id": 8`)},
		"Payouts.Request": {
			change("Payouts.Request", `"base_currency": "XTS",`, ""),
			change("Payouts.Request", `"confirmation_required": false,`, ""),
			change("Payouts.Request", `"replayed": true`, `"replayed": null`),
		},
		"Payouts.List": {`[{"id":1,"status":"pending","amount":{"requested":"1"}}]`},
		"Payouts.Methods": {
			change("Payouts.Methods", `"methods": []`, `"methods": [{"currency_id":7}]`),
			change("Payouts.Methods", `"confirmation_required": false,`, ""),
		},
		"Verification.Identity": {
			change("Verification.Identity", `"sdk-fixture"`, `"another-public-id"`),
			change("Verification.Identity", `"verification_id": 1`, `"verification_id": 2`),
			change("Verification.Identity", `"verification_uuid": "sdk-fixture"`, `"verification_uuid": "other"`),
			change("Verification.Identity", `"source": "manual_kyc",`, ""),
			change("Verification.Identity", `"manual_kyc"`, `"other"`),
			change("Verification.Identity", `"sdk-fixture"`, `"0007"`),
		},
		"Verification.SubmitIdentity": {
			change("Verification.SubmitIdentity", `"sdk-fixture"`, `null`),
			change("Verification.SubmitIdentity", `"sdk-fixture"`, `"  "`),
			change("Verification.SubmitIdentity", `"manual_kyc"`, `null`),
		},
		"Verification.IdentityActions": {
			`{"actions":{"status":{"key":"pending"},"allowed_actions":{"wait_review":{},"resubmit_after_reject":{"allowed":false}}}}`,
			change("Verification.IdentityActions", `"verification_uuid"`, `"other_field"`),
			change("Verification.IdentityActions", `"sdk-fixture"`, `"unrelated"`),
		},
		"Verification.Requirements": {`{"requirements":{"identity":{"current":{"key":"pending"}},"card":{"current":{"key":"pending"}}}}`},
		"Verification.Submit": {
			`{"requirements":{"order":{"id":7},"identity":{"current":{"key":"pending"}},"card":{"current":{"key":"pending"}}}}`,
			change("Verification.Submit", `"submitted": []`, `"submitted":{"identity":{"id":1,"purpose":"identity","uuid":"opaque","status":{"key":"pending"}}}`),
			change("Verification.Submit", `"submitted": []`, `"submitted":{"identity":{"id":1,"purpose":"identity","uuid":"1","source":"manual_kyc","status":{"key":"pending"}}}`),
		},
		"Files.Begin": {
			change("Files.Begin", `"file": {},`, ""),
			change("Files.Begin", `"file": {}`, `"file": null`),
			change("Files.Begin", "70df4c90", "invalid"),
			change("Files.Begin", `"identity_verification"`, `"card_verification"`),
			change("Files.Begin", `"pending"`, `"committed"`),
			change("Files.Begin", `"max_bytes": 1048576`, `"max_bytes": 0`),
		},
		"Files.Status": {
			change("Files.Status", `"max_bytes": 0`, `"max_bytes": -1`),
			change("Files.Status", "70df4c90", "11df4c90"),
		},
		"Files.Commit": {
			change("Files.Commit", "70df4c90", "11df4c90"),
			change("Files.Commit", `"committed"`, `"pending"`),
			change("Files.Commit", `"max_bytes": 1048576`, `"max_bytes": 0`),
			change("Files.Commit", `"max_bytes": 1048576`, `"max_bytes": -0`),
			change("Files.Commit", `"size": 16`, `"size": -1`),
			change("Files.Commit", `"size": 16`, `"size": 17`),
			change("Files.Commit", "70188c6d", "zz188c6d"),
			change("Files.Commit", "70188c6d", "0188c6d"),
		},
		"Files.AttachField": {`{"file":{"token":"opaque","public_id":"ref","name":"","extension":"","mime_type":"","expires_at":"now"}}`},
		"Subscriptions.Get": {
			change("Subscriptions.Get", `"payload_version": "v2"`, `"payload_version": "v1"`),
			change("Subscriptions.Get", `"hmac-sha256-v2"`, `"hmac-sha256-v1"`),
		},
		"Subscriptions.Test": {
			change("Subscriptions.Test", `"deliveries": []`, `"deliveries":[{"id":"d","endpoint_id":"e","status":"queued","payload_version":"v1","signature_version":"v2","retry_blocked_reason":null}]`),
			change("Subscriptions.Test", `"deliveries": []`, `"deliveries":[{"id":"d","endpoint_id":"e","status":"queued","payload_version":"v2","signature_version":null,"retry_blocked_reason":null}]`),
		},
		"Subscriptions.RotateSecret": {`{"endpoint":{"id":"ref","secret":""}}`},
		"Subscriptions.List":         {`{"endpoints":[{}],"events":[],"limits":{}}`},
		"Notifications.Events": {
			`{"events":[{"id":"evt"}]}`,
			change("Notifications.Events", `"payload_version": "v2"`, `"payload_version": "v1"`),
		},
		"Notifications.Event": {
			change("Notifications.Event", `"deliveries_count": 0`, `"deliveries_count":1,"deliveries":[{"id":"d","status":"queued","payload_version":"v2","signature_version":"v1","retry_blocked_reason":null}]`),
		},
		"Notifications.Deliveries": {
			`{"deliveries":[{"id":"d"}]}`,
			change("Notifications.Deliveries", `"payload_version": "v2"`, `"payload_version": "v1"`),
		},
		"Notifications.Delivery": {
			change("Notifications.Delivery", `"signature_version": "v2"`, `"signature_version": "v1"`),
			change("Notifications.Delivery", `"retry_blocked_reason": null`, `"retry_blocked_reason": "other"`),
			change("Notifications.Delivery", `"payload_version": "v2",`, ""),
		},
	}
	for id, method := range methods {
		name := method.Service + "." + method.Method
		for index, result := range invalid[name] {
			t.Run(fmt.Sprintf("%s/%d", name, index), func(t *testing.T) {
				client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 200, result) })
				err := invokeOperation(t, client, method, operations[id])
				var failure *exchanger.ProtocolError
				if !errors.As(err, &failure) || failure.Meta.RequestID != "contract" {
					t.Fatalf("malformed projection accepted or metadata lost: %v", err)
				}
			})
		}
		delete(invalid, name)
	}
	if len(invalid) > 0 {
		t.Fatal("unbound projection examples")
	}
}

// sampleOrderTerms supplies order probes with a complete decision state
// and exact settlement amounts. Each fixture selects its own identifiers.
const sampleOrderTerms = `"status":{"id":91,"key":"waiting_for_new_provider","name":"Review",` +
	`"is_final":false,"is_payment_flow":false,"is_problem":false},` +
	`"amounts":{"give":"10","receive":"20","rate":null,"give_with_commission":null,"receive_with_commission":null}`

// TestPageLimits checks the same 100-member boundary for a plain order array,
// cursor-based receipt metadata and wrapped notification collections.
func TestPageLimits(t *testing.T) {
	for _, count := range []int{100, 101} {
		array := func(member string) string {
			return "[" + strings.Repeat(member+",", count-1) + member + "]"
		}
		client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			var payload string
			switch {
			case strings.HasSuffix(r.URL.Path, "/orders"):
				payload = array(`{"id":1,"public_id":"order",` + sampleOrderTerms + `}`)
			case strings.HasSuffix(r.URL.Path, "/receipts"):
				receipts := make([]string, count)
				for index := range receipts {
					receipts[index] = fmt.Sprintf(`{"id":%d}`, index+1)
				}
				payload = `{"receipts":[` + strings.Join(receipts, ",") + `],"next_after_id":null}`
			case strings.HasSuffix(r.URL.Path, "/events"):
				payload = `{"events":` + array(`{"id":"event","type":"order","status":"queued","payload":{"payload_version":"v2"},"deliveries_count":0}`) + `}`
			case strings.HasSuffix(r.URL.Path, "/deliveries"):
				payload = `{"deliveries":` + array(`{"id":"delivery","status":"queued","payload_version":"v2","signature_version":"v2","retry_blocked_reason":null}`) + `}`
			default:
				t.Error("unexpected request")
			}
			writeResult(t, w, 200, payload)
		})
		_, orders := client.History.List(t.Context(), exchanger.OrderQuery{})
		_, receipts := client.Payments.Receipts(t.Context(), "order", exchanger.ReceiptQuery{Limit: 100})
		_, events := client.Notifications.Events(t.Context(), exchanger.EventQuery{})
		_, deliveries := client.Notifications.Deliveries(t.Context(), exchanger.DeliveryQuery{})
		for _, err := range []error{orders, receipts, events, deliveries} {
			var protocol *exchanger.ProtocolError
			if (count == 100 && err != nil) || (count > 100 && !errors.As(err, &protocol)) {
				t.Fatalf("unexpected result for %d entries: %v", count, err)
			}
		}
	}
}

// TestExchangeDecisions changes one property of an otherwise valid response
// so that a missing nested decision, conflicting route or simulated mutation
// cannot be hidden behind a different structural failure.
func TestExchangeDecisions(t *testing.T) {
	const snapshot = `{"route_id":7,"version":"v1","hash":"hash","expiry_signature":"proof",` +
		`"generated_at":"start","expires_at":"end"}`
	const quote = `{"selector_fees":{"mode":"single","options":[]},"route":{"id":7},"amounts":{"give":"10","receive":"20"},"rate":{"value":"2","modes":{}}}`
	const preflight = `{"allowed":false,"checks":{"local":"failed","external":"deferred"},` +
		`"quote":` + quote + `,"snapshot":` + snapshot + `,"missing_fields":[],"validation_issues":[],"validation_errors":{},` +
		`"operation_contract":{"version":"operation-v1","operation":{},"contract":{},"route":{"id":7},"snapshot":` + snapshot + `},"requirements":{}}`
	const simulation = `{"simulation":{"id":"sim","event_id":"event","preflight":` + preflight +
		`,"created_task_id":null,"will_create_order":false}}`
	for _, test := range []struct {
		field       string
		replacement string
		simulate    bool
	}{
		{`"allowed":false,`, "", false},
		{`"allowed":false`, `"allowed":null`, false},
		{`"give":"10"`, `"give":""`, false},
		{`"route_id":7`, `"route_id":9`, false},
		{`"version":"operation-v1"`, `"version":""`, false},
		{`"route":{"id":7},"snapshot":` + snapshot, `"route":{"id":9},"snapshot":` + strings.Replace(snapshot, `"route_id":7`, `"route_id":9`, 1), false},
		{`"will_create_order":false`, `"will_create_order":true`, true},
		{`"created_task_id":null`, `"created_task_id":0`, true},
		{`"created_task_id":null,`, "", true},
		{`"event_id":"event",`, "", true},
		{`"route_id":7`, `"route_id":9`, true},
	} {
		source := `{"preflight":` + preflight + `}`
		if test.simulate {
			source = simulation
		}
		body := strings.Replace(source, test.field, test.replacement, 1)
		if body == source || !json.Valid([]byte(body)) {
			t.Fatal("invalid mutation example")
		}
		client := fixtureClient(t, func(w http.ResponseWriter, _ *http.Request) { writeResult(t, w, 200, body) })
		var err error
		if test.simulate {
			_, err = client.Exchange.Simulate(t.Context(), sampleOrderInput())
		} else {
			_, err = client.Exchange.Preflight(t.Context(), sampleOrderInput())
		}
		var failure *exchanger.ProtocolError
		if !errors.As(err, &failure) {
			t.Fatalf("accepted invalid field %s", test.field)
		}
	}
}
