package exchanger_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// receiverID is a synthetic endpoint UUID shared by the receiver tests.
// Its mixed-case spelling makes accidental normalization on the wire visible.
const receiverID = "70dF4c90-2e0c-4f51-bf22-675fb00c6210"

// TestSubscriptionFieldLimits uses valid companion values so each rejection
// identifies a single contract violation. A non-nil empty event selection
// must not silently disappear from a patch that also changes the name.
func TestSubscriptionFieldLimits(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid subscription reached the transport")
	})
	ctx := t.Context()
	const prefix = "https://receiver.example.test/"
	events := make([]string, 51)
	for index := range events {
		events[index] = fmt.Sprintf("order.event%d", index)
	}
	for _, tc := range []struct {
		label  string
		change func(*exchanger.SubscriptionInput)
	}{
		{"long name", func(input *exchanger.SubscriptionInput) { input.Name = strings.Repeat("名", 81) }},
		{"blank name", func(input *exchanger.SubscriptionInput) { input.Name = "  " }},
		{"long URL", func(input *exchanger.SubscriptionInput) { input.URL = prefix + strings.Repeat("a", 501-len(prefix)) }},
		{"URL with a raw space", func(input *exchanger.SubscriptionInput) { input.URL = prefix + "a b" }},
		{"empty events", func(input *exchanger.SubscriptionInput) { input.Events = []string{} }},
		{"too many events", func(input *exchanger.SubscriptionInput) { input.Events = events }},
		{"blank event", func(input *exchanger.SubscriptionInput) { input.Events = []string{"api.test", " "} }},
		{"long event", func(input *exchanger.SubscriptionInput) {
			input.Events = []string{"api.test", strings.Repeat("名", 121)}
		}},
		{"old protocol", func(input *exchanger.SubscriptionInput) { input.PayloadVersion = "v1" }},
	} {
		t.Run(tc.label, func(t *testing.T) {
			input := exchanger.SubscriptionInput{Name: "Receiver", URL: prefix, Events: []string{"api.test"}, PayloadVersion: "v2"}
			tc.change(&input)
			patch := exchanger.SubscriptionUpdate{Name: input.Name, URL: input.URL, Events: input.Events, PayloadVersion: input.PayloadVersion}
			if _, err := client.Subscriptions.Subscribe(ctx, input); !isInvalid(err) {
				t.Errorf("accepted invalid subscription: %v", err)
			}
			if _, err := client.Subscriptions.Update(ctx, receiverID, patch); !isInvalid(err) {
				t.Errorf("accepted invalid patch: %v", err)
			}
		})
	}
	for _, patch := range []exchanger.SubscriptionUpdate{
		{}, {Name: "Receiver", Status: "enabled"}, {URL: prefix, Status: "Paused"},
		{Events: []string{"api.test"}, Status: " "}, {PayloadVersion: "V2"},
	} {
		if _, err := client.Subscriptions.Update(ctx, receiverID, patch); !isInvalid(err) {
			t.Errorf("invalid partial update: %v", err)
		}
	}
}

// TestSubscriptionAtLimits exercises valid maximum lengths and every
// permitted status. Omitted fields in a status-only patch must leave the
// destination, event list and protocol untouched.
func TestSubscriptionAtLimits(t *testing.T) {
	examples := resultFixtures(t)
	const prefix = "https://receiver.example.test/"
	input := exchanger.SubscriptionInput{
		Name:           strings.Repeat("名", 80),
		URL:            prefix + strings.Repeat("a", 500-len(prefix)),
		Events:         make([]string, 50),
		PayloadVersion: "v2",
	}
	for index := range input.Events {
		input.Events[index] = fmt.Sprintf("order.event%d", index)
	}
	input.Events[49] = strings.Repeat("名", 120)
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		var fields map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
			t.Error(err)
		}
		if _, statusPatch := fields["status"]; !statusPatch {
			var choices []string
			if err := json.Unmarshal(fields["events"], &choices); err != nil || len(choices) != 50 || choices[49] != input.Events[49] {
				t.Error("event names changed at the subscription limit")
			}
			if string(fields["payload_version"]) != `"v2"` {
				t.Error("missing explicit payload version")
			}
		}
		if r.Method == http.MethodPatch {
			if !strings.HasSuffix(r.URL.Path, "/"+receiverID) {
				t.Error("endpoint UUID changed")
			}
			if _, ok := fields["status"]; ok && len(fields) != 1 {
				t.Error("status patch overwrote other fields")
			}
			writeResult(t, w, 200, string(examples["Subscriptions.Update"]))
			return
		}
		writeResult(t, w, 201, string(examples["Subscriptions.Subscribe"]))
	})
	ctx := t.Context()
	if _, err := client.Subscriptions.Subscribe(ctx, input); err != nil {
		t.Fatal(err)
	}
	changes := exchanger.SubscriptionUpdate{Name: input.Name, URL: input.URL, Events: input.Events, PayloadVersion: input.PayloadVersion}
	if _, err := client.Subscriptions.Update(ctx, receiverID, changes); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"active", "paused", "disabled"} {
		if _, err := client.Subscriptions.Update(ctx, receiverID, exchanger.SubscriptionUpdate{Status: status}); err != nil {
			t.Fatal(err)
		}
	}
}

// TestWebhookRequestIdentifiers checks every webhook path and filter.
// An explicitly supplied empty endpoint ID must not turn a targeted test
// into a broadcast to all subscriptions.
func TestWebhookRequestIdentifiers(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) { t.Error("malformed webhook identifier reached HTTP") })
	ctx := t.Context()
	if _, err := client.Subscriptions.Test(ctx, exchanger.TestEventInput{EventType: " "}); !isInvalid(err) {
		t.Error("blank test event type was accepted")
	}
	for _, id := range []string{"", "endpoint", "70df4c90-2e0c-4f51-bf22-675fb00c621z", " " + receiverID} {
		check := func(operation string, err error) {
			t.Helper()
			if !isInvalid(err) {
				t.Errorf("%s accepted a malformed UUID: %v", operation, err)
			}
		}
		_, err := client.Subscriptions.Get(ctx, id)
		check("Get", err)
		_, err = client.Subscriptions.Update(ctx, id, exchanger.SubscriptionUpdate{Name: "Receiver"})
		check("Update", err)
		_, err = client.Subscriptions.Unsubscribe(ctx, id)
		check("Unsubscribe", err)
		_, err = client.Subscriptions.RotateSecret(ctx, id)
		check("RotateSecret", err)
		_, err = client.Notifications.Event(ctx, id)
		check("Event", err)
		_, err = client.Notifications.Delivery(ctx, id)
		check("Delivery", err)
		_, err = client.Notifications.Retry(ctx, id)
		check("Retry", err)
		_, err = client.Subscriptions.Test(ctx, exchanger.TestEventInput{EndpointID: &id})
		check("Test", err)
		if id != "" {
			_, err = client.Notifications.Deliveries(ctx, exchanger.DeliveryQuery{EndpointID: id})
			check("endpoint filter", err)
			_, err = client.Notifications.Deliveries(ctx, exchanger.DeliveryQuery{EventID: id})
			check("event filter", err)
		}
	}
}

// TestWebhookSampleDestination confirms that a dedicated test delivery
// retains its explicit destination. Omission remains meaningful and must
// produce a request without an endpoint filter.
func TestWebhookSampleDestination(t *testing.T) {
	sample := resultFixtures(t)["Subscriptions.Test"]
	for _, target := range []*string{nil, new(receiverID)} {
		client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			var body map[string]json.RawMessage
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			value, exists := body["endpoint_id"]
			if (target == nil && exists) || (target != nil && string(value) != fmt.Sprintf("%q", *target)) {
				t.Error("sample destination changed")
			}
			writeResult(t, w, 201, string(sample))
		})
		if _, err := client.Subscriptions.Test(t.Context(), exchanger.TestEventInput{EndpointID: target}); err != nil {
			t.Fatal(err)
		}
	}
}
