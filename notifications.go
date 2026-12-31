package exchanger

import (
	"context"
	"iter"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
	"github.com/iexexchanger/exchanger-sdk-go/webhook"
)

// Notifications links webhook events to individual deliveries and authenticates
// inbound payloads. One event can reach multiple destinations and one delivery
// can have several attempts. Deduplicate business work by the verified event
// ID.
//
// [Client.Notifications] uses the account session only for delivery history and
// retry requests. Local signature verification requires the individual
// receiver's secret and performs no network activity.
type Notifications struct {
	nonBody
	session *session
}

// Events reads a page of webhook events matching resource, type, status or
// trace filters.
//
// Use event IDs to correlate a resource change with all its scheduled
// deliveries. The number of deliveries is separate from the number of business
// events. Reading this list schedules no additional notifications. Invalid
// resource or event filters can prevent a history search.
func (service *Notifications) Events(
	ctx context.Context,
	query EventQuery,
	options ...Options,
) (*Result[EventList], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[EventList](
		ctx,
		service.session,
		operation.NotificationsEvents,
		arguments{Query: values},
		checkEventList,
		options,
	)
}

// EventPages traverses webhook events on demand for a fixed resource or time
// selection.
//
// Choose a positive maxPages value and commit each group of event IDs before
// advancing the checkpoint. A missing or repeated continuation fails the scan.
// Stop early when the target event is found. Each page exposes its records
// through Data.Events.
func (service *Notifications) EventPages(
	ctx context.Context,
	query EventQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[EventList], error] {
	values, err := query.values()
	return pages[EventList](
		ctx,
		service.session,
		operation.NotificationsEvents,
		values,
		err,
		maxPages,
		checkEventList,
		options,
	)
}

// Event retrieves a recorded webhook event and its associated delivery
// information by event ID.
//
// Inspect the resource and correlation identifiers to trace the originating API
// action. An event can have more than one delivery. Use the
// destination-specific delivery ID for troubleshooting or retrying a single
// notification. The event must be visible to the authenticated integration.
func (service *Notifications) Event(
	ctx context.Context,
	event string,
	options ...Options,
) (*Result[EventRecord], error) {
	return perform[EventRecord](
		ctx,
		service.session,
		operation.NotificationsEvent,
		arguments{Path: map[string]string{"event": event}},
		checkEventRecord,
		options,
	)
}

// Deliveries lists delivery records matching an endpoint, event, status or
// correlation ID.
//
// Check the current attempt and next retry time when diagnosing a failed
// destination. A scheduled retry can already exist. This read does not start a
// new attempt or change the receiver configuration. The server can reject
// unsupported attempt filters.
func (service *Notifications) Deliveries(
	ctx context.Context,
	query DeliveryQuery,
	options ...Options,
) (*Result[DeliveryList], error) {
	values, err := query.values()
	if err != nil {
		return nil, err
	}
	return perform[DeliveryList](
		ctx,
		service.session,
		operation.NotificationsDeliveries,
		arguments{Query: values},
		checkDeliveryList,
		options,
	)
}

// DeliveryPages iterates through the selected delivery records under a positive
// request budget.
//
// Keep the same endpoint and status filters across pages. Process each
// delivery's attempts before saving progress. If the iterator reports an error,
// retain the previous checkpoint and avoid retrying deliveries based on an
// incomplete scan. Each result groups the page under Data.Deliveries.
func (service *Notifications) DeliveryPages(
	ctx context.Context,
	query DeliveryQuery,
	maxPages int,
	options ...Options,
) iter.Seq2[*Result[DeliveryList], error] {
	values, err := query.values()
	return pages[DeliveryList](
		ctx,
		service.session,
		operation.NotificationsDeliveries,
		values,
		err,
		maxPages,
		checkDeliveryList,
		options,
	)
}

// Delivery looks up one delivery by ID and reports its attempts, receiver
// response and retry state.
//
// Inspect the latest HTTP status, recorded error and any retry restriction
// before requesting another attempt. A remote response body can contain private
// diagnostic data. Keep it out of routine logs.
func (service *Notifications) Delivery(
	ctx context.Context,
	delivery string,
	options ...Options,
) (*Result[DeliveryRecord], error) {
	return perform[DeliveryRecord](
		ctx,
		service.session,
		operation.NotificationsDelivery,
		arguments{
			Path: map[string]string{"delivery": delivery},
		},
		checkDeliveryRecord,
		options,
	)
}

// Retry requests another attempt for a specific delivery and returns its
// updated state.
//
// Inspect the retry restriction first. An archived protocol can produce HTTP
// 409 with reason protocol_retired. A successful request does not prove
// receipt. Check the delivery again after a timeout and deduplicate by event ID
// at the receiver. Inspect [APIError] details to distinguish protocol
// retirement from a temporary failure.
func (service *Notifications) Retry(
	ctx context.Context,
	delivery string,
	options ...Options,
) (*Result[DeliveryRecord], error) {
	return perform[DeliveryRecord](
		ctx,
		service.session,
		operation.NotificationsRetry,
		arguments{
			Path: map[string]string{"delivery": delivery},
		},
		checkDeliveryRecord,
		options,
	)
}

// Verifier constructs a local verifier for a single receiver's signing secret
// without using REST credentials.
//
// Supply the secret returned at subscription creation or rotation. Authenticate
// the original body bytes and all signed header values before processing a
// notification. Reject failed verification and deduplicate successful
// deliveries by event ID. A blank secret is invalid. Options apply only to this
// verifier. Invalid body limits return an error before any delivery is
// processed.
func (service *Notifications) Verifier(secret string, options ...webhook.Option) (*webhook.Verifier, error) {
	return webhook.New(secret, options...)
}
