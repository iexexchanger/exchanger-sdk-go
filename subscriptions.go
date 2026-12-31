package exchanger

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Subscriptions configures webhook destinations, event selections and signing
// secrets. Creation and rotation expose a secret once. Keep it privately with
// the matching destination and provision the receiver before relying on
// deliveries.
//
// [Client.Subscriptions] uses the client's REST credentials to administer
// endpoints. A destination's signing secret is returned to the caller and is
// never substituted for the REST signing key.
type Subscriptions struct {
	nonBody
	session *session
}

// List reads the current webhook endpoints, subscribable event catalog and
// account limits.
//
// Use the published event names when creating or updating an endpoint. Inspect
// existing URLs and statuses before repeating a registration whose response was
// lost. Listing displays fingerprints without revealing the signing secrets.
// Endpoint discovery requires the webhook read scope.
func (service *Subscriptions) List(ctx context.Context, options ...Options) (*Result[SubscriptionList], error) {
	return perform[SubscriptionList](
		ctx,
		service.session,
		operation.SubscriptionsList,
		arguments{},
		checkSubscriptionList,
		options,
	)
}

// Subscribe registers an HTTPS receiver for a selected set of events.
//
// Supply a name, destination and event keys from the catalog. Store the
// returned endpoint ID and one-time signing secret together. On an uncertain
// response, check the existing subscriptions before registering another
// destination. Ordinary reads cannot recover the secret. Read
// Data.Endpoint.Secret once and provision [Notifications.Verifier] for that
// destination.
func (service *Subscriptions) Subscribe(
	ctx context.Context,
	input SubscriptionInput,
	options ...Options,
) (*Result[SubscriptionReceipt], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[SubscriptionReceipt](
		ctx,
		service.session,
		operation.SubscriptionsSubscribe,
		arguments{JSON: body},
		checkSubscriptionReceipt,
		options,
	)
}

// Test queues an api.test notification and reports the event and scheduled
// delivery IDs.
//
// Select a sample event type and optionally restrict it to one endpoint. The
// deliveries list may be empty if nothing matches. Scheduling succeeds
// independently of receiver acknowledgement. Check delivery history before
// queuing another sample. An empty TestEventInput selects the installation
// defaults.
func (service *Subscriptions) Test(
	ctx context.Context,
	input TestEventInput,
	options ...Options,
) (*Result[WebhookTestResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[WebhookTestResult](
		ctx,
		service.session,
		operation.SubscriptionsTest,
		arguments{JSON: body},
		checkWebhookTestResult,
		options,
	)
}

// Get reads the configuration and delivery health of a registered endpoint by
// ID.
//
// Compare the URL, subscribed events and status with the intended settings
// after an update. The fingerprint can help identify the installed secret, but
// the response cannot be used to reconstruct that secret. The endpoint must
// belong to the integration whose credentials are in use.
func (service *Subscriptions) Get(
	ctx context.Context,
	webhook string,
	options ...Options,
) (*Result[EndpointResult], error) {
	return perform[EndpointResult](
		ctx,
		service.session,
		operation.SubscriptionsGet,
		arguments{Path: map[string]string{"webhook": webhook}},
		checkEndpointResult,
		options,
	)
}

// Update applies a partial change to an existing receiver and returns the
// updated endpoint.
//
// Provide only the properties that should change. Verify the returned
// destination, event selection and status. If the reply is interrupted, read
// the endpoint before repeating a change that affects future deliveries. An
// empty SubscriptionUpdate is rejected before dispatch.
func (service *Subscriptions) Update(
	ctx context.Context,
	webhook string,
	input SubscriptionUpdate,
	options ...Options,
) (*Result[EndpointResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[EndpointResult](
		ctx,
		service.session,
		operation.SubscriptionsUpdate,
		arguments{
			Path: map[string]string{"webhook": webhook},
			JSON: body,
		},
		checkEndpointResult,
		options,
	)
}

// Unsubscribe deletes the selected webhook endpoint and reports its ID and
// deletion flag.
//
// Confirm the destination ID before removal. Already received events remain the
// consumer's responsibility. If the request times out, reconcile against the
// endpoint list before attempting another deletion. A previously removed
// endpoint can leave no matching subscription to delete.
func (service *Subscriptions) Unsubscribe(
	ctx context.Context,
	webhook string,
	options ...Options,
) (*Result[Deletion], error) {
	return perform[Deletion](
		ctx,
		service.session,
		operation.SubscriptionsUnsubscribe,
		arguments{Path: map[string]string{"webhook": webhook}},
		checkDeletion,
		options,
	)
}

// RotateSecret replaces the signing secret for one endpoint and returns the new
// secret once.
//
// Update the receiver's secret store for that endpoint and verify a test
// delivery. A lost response can leave the endpoint using a different secret.
// Inspect its fingerprint and coordinate recovery before issuing another
// rotation. Rotation requires write permission for the specified endpoint.
func (service *Subscriptions) RotateSecret(
	ctx context.Context,
	webhook string,
	options ...Options,
) (*Result[SubscriptionReceipt], error) {
	return perform[SubscriptionReceipt](
		ctx,
		service.session,
		operation.SubscriptionsRotateSecret,
		arguments{Path: map[string]string{"webhook": webhook}},
		checkSubscriptionReceipt,
		options,
	)
}
