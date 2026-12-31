package exchanger

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// System checks installation availability, authentication and account health.
// Start with the public ping, then use the signed ping to distinguish a
// connectivity problem from a credential failure.
//
// [Client.System] keeps the unauthenticated and signed checks on the same
// origin so a successful probe identifies the installation that will receive
// subsequent requests.
type System struct {
	nonBody
	session *session
}

// Check reads the site's display name, status and clock without sending
// credentials.
//
// Use this probe before configuring a token. A successful response confirms
// public API reachability only. The server clock can help diagnose rejected
// signed requests when the local clock differs. A call to [System.Authenticate]
// can test the credential pair once this probe succeeds.
func (service *System) Check(ctx context.Context, options ...Options) (*Result[Ping], error) {
	return perform[Ping](ctx, service.session, operation.SystemCheck, arguments{}, checkPing, options)
}

// Authenticate checks the configured token and HMAC secret against the private
// ping endpoint.
//
// The reply carries the installation's name, status and time. A successful
// signature check says nothing about permission to create orders. Inspect the
// token on the account profile before enabling writes. Authentication failures
// surface as an [APIError] when the service returns a valid rejection.
func (service *System) Authenticate(ctx context.Context, options ...Options) (*Result[Ping], error) {
	return perform[Ping](ctx, service.session, operation.SystemAuthenticate, arguments{}, checkPing, options)
}

// Health reads the current client's integration health, including token,
// security and quota diagnostics.
//
// Use the returned component states to distinguish a webhook problem from an
// exhausted quota or disabled token. The health status can report a problem
// even when the HTTP request succeeds. Read Data.Health.Status before
// interpreting individual diagnostics.
func (service *System) Health(ctx context.Context, options ...Options) (*Result[HealthReport], error) {
	return perform[HealthReport](
		ctx,
		service.session,
		operation.SystemHealth,
		arguments{},
		checkHealthReport,
		options,
	)
}

// Scopes loads the installation's scope catalog with risk labels and affected
// endpoints.
//
// Use these descriptions when choosing permissions for a new token. A grantable
// scope in the catalog may still be absent from the current token. Read the
// profile for the actual grants. Reading the scope catalog requires permission
// to inspect scopes.
func (service *System) Scopes(ctx context.Context, options ...Options) (*Result[ScopeList], error) {
	return perform[ScopeList](ctx, service.session, operation.SystemScopes, arguments{}, checkScopeList, options)
}

// Usage reports token usage, quota windows and any billing estimate available
// to this client.
//
// The daily and monthly limits can be absent. Keep that distinction when
// calculating remaining capacity, and present the estimated amount with its
// reported currency. The report does not reserve future requests. Use the reset
// times on Data.Quota when available to plan the next batch.
func (service *System) Usage(ctx context.Context, options ...Options) (*Result[UsageSummary], error) {
	return perform[UsageSummary](
		ctx,
		service.session,
		operation.SystemUsage,
		arguments{},
		checkUsageSummary,
		options,
	)
}
