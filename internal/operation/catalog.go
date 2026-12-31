// Code generated from the reviewed Public API contract. DO NOT EDIT.

// Package operation identifies the HTTP contract of each resource method.
// Callers pass a definition by value when preparing a request.
package operation

// Definition describes a route before any path arguments or request body
// are bound. Signed and KeyRequired select the operation's credential policy.
type Definition struct {
	Method      string
	Path        string
	Signed      bool
	KeyRequired bool
	Body        string
}

// SystemCheck defines a public GET request.
// Public health ping.
var SystemCheck = Definition{
	Method:      "GET",
	Path:        "/ping",
	Signed:      false,
	KeyRequired: false,
	Body:        "none",
}

// SystemAuthenticate defines a signed GET request.
// Authenticated health ping.
var SystemAuthenticate = Definition{
	Method:      "GET",
	Path:        "/private/ping",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// SystemHealth defines a signed GET request.
// Current client API health.
var SystemHealth = Definition{
	Method:      "GET",
	Path:        "/private/health/client",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// SystemScopes defines a signed GET request.
// List public API scopes.
var SystemScopes = Definition{
	Method:      "GET",
	Path:        "/private/scopes",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// SystemUsage defines a signed GET request.
// API usage, quota and billing summary.
var SystemUsage = Definition{
	Method:      "GET",
	Path:        "/private/usage",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// RegistryPublicContracts defines a public GET request.
// Public contract version registry.
var RegistryPublicContracts = Definition{
	Method:      "GET",
	Path:        "/public/contracts",
	Signed:      false,
	KeyRequired: false,
	Body:        "none",
}

// RegistryPublicContract defines a public GET request.
// Show one public contract version.
var RegistryPublicContract = Definition{
	Method:      "GET",
	Path:        "/public/contracts/{contract}",
	Signed:      false,
	KeyRequired: false,
	Body:        "none",
}

// RegistryPublicSchemas defines a public GET request.
// Public JSON Schema registry.
var RegistryPublicSchemas = Definition{
	Method:      "GET",
	Path:        "/public/schemas",
	Signed:      false,
	KeyRequired: false,
	Body:        "none",
}

// RegistryPublicSchema defines a public GET request.
// Show one JSON Schema.
var RegistryPublicSchema = Definition{
	Method:      "GET",
	Path:        "/public/schemas/{schema}",
	Signed:      false,
	KeyRequired: false,
	Body:        "none",
}

// RegistryContracts defines a signed GET request.
// Authenticated contract version registry.
var RegistryContracts = Definition{
	Method:      "GET",
	Path:        "/private/contracts",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// RegistryContract defines a signed GET request.
// Show authenticated contract version.
var RegistryContract = Definition{
	Method:      "GET",
	Path:        "/private/contracts/{contract}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// RegistrySchemas defines a signed GET request.
// Authenticated JSON Schema registry.
var RegistrySchemas = Definition{
	Method:      "GET",
	Path:        "/private/schemas",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// RegistrySchema defines a signed GET request.
// Show authenticated JSON Schema.
var RegistrySchema = Definition{
	Method:      "GET",
	Path:        "/private/schemas/{schema}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogPaymentSystems defines a signed GET request.
// List active payment systems.
var CatalogPaymentSystems = Definition{
	Method:      "GET",
	Path:        "/private/exchange/payment-systems",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogRoutes defines a signed GET request.
// List active exchange routes.
var CatalogRoutes = Definition{
	Method:      "GET",
	Path:        "/private/exchange/routes",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogRoute defines a signed GET request.
// Show active exchange route.
var CatalogRoute = Definition{
	Method:      "GET",
	Path:        "/private/exchange/routes/{route}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogResolve defines a signed GET request.
// Show exchange route details by currency pair.
var CatalogResolve = Definition{
	Method:      "GET",
	Path:        "/private/exchange/routes/details",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogDetails defines a signed GET request.
// Show exchange route details by id.
var CatalogDetails = Definition{
	Method:      "GET",
	Path:        "/private/exchange/routes/{route}/details",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogCapabilities defines a signed GET request.
// Show route capability matrix by id.
var CatalogCapabilities = Definition{
	Method:      "GET",
	Path:        "/private/exchange/routes/{route}/capabilities",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogPairDetails defines a signed GET request.
// Show exchange route details by selected currency pair ids.
var CatalogPairDetails = Definition{
	Method:      "GET",
	Path:        "/private/exchange/routes/{from}/{to}/details",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// CatalogPairCapabilities defines a signed GET request.
// Show route capability matrix by selected currency pair ids.
var CatalogPairCapabilities = Definition{
	Method:      "GET",
	Path:        "/private/exchange/routes/{from}/{to}/capabilities",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// ExchangeQuote defines a signed POST request.
// Preview exchange calculation.
var ExchangeQuote = Definition{
	Method:      "POST",
	Path:        "/private/exchange/quotes",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// ExchangeSimulate defines a signed POST request.
// Simulate exchange order creation without writing tasks.
var ExchangeSimulate = Definition{
	Method:      "POST",
	Path:        "/private/sandbox/exchange/orders/simulate",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// ExchangePreflight defines a signed POST request.
// Validate an exchange order before creation.
var ExchangePreflight = Definition{
	Method:      "POST",
	Path:        "/private/exchange/orders/preflight",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// ExchangeSubmit defines a signed POST request.
// Create exchange order.
var ExchangeSubmit = Definition{
	Method:      "POST",
	Path:        "/private/exchange/orders",
	Signed:      true,
	KeyRequired: true,
	Body:        "json",
}

// OrdersFind defines a signed GET request.
// Show current client exchange order.
var OrdersFind = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// OrdersCancelByDelete defines a signed DELETE request.
// Cancel current client exchange order.
var OrdersCancelByDelete = Definition{
	Method:      "DELETE",
	Path:        "/private/exchange/orders/{order}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// OrdersStatus defines a signed GET request.
// Show compact order status.
var OrdersStatus = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}/status",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// OrdersActions defines a signed GET request.
// Show order state machine and allowed actions.
var OrdersActions = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}/actions",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// OrdersConfirm defines a signed POST request.
// Confirm payment or mark order unpaid.
var OrdersConfirm = Definition{
	Method:      "POST",
	Path:        "/private/exchange/orders/{order}/confirm",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// OrdersCancel defines a signed POST request.
// Cancel current client exchange order.
var OrdersCancel = Definition{
	Method:      "POST",
	Path:        "/private/exchange/orders/{order}/cancel",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// OrdersSummary defines a signed GET request.
// Read a compact order status.
var OrdersSummary = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}/status-summary",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// HistoryPublicStatuses defines a public GET request.
// Public order status dictionary.
var HistoryPublicStatuses = Definition{
	Method:      "GET",
	Path:        "/public/orders/statuses",
	Signed:      false,
	KeyRequired: false,
	Body:        "none",
}

// HistoryStatuses defines a signed GET request.
// Order status dictionary.
var HistoryStatuses = Definition{
	Method:      "GET",
	Path:        "/private/orders/statuses",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// HistoryList defines a signed GET request.
// List current client orders.
var HistoryList = Definition{
	Method:      "GET",
	Path:        "/private/orders",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// HistoryGet defines a signed GET request.
// Show one current client order.
var HistoryGet = Definition{
	Method:      "GET",
	Path:        "/private/orders/{order}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PaymentsInstructions defines a signed GET request.
// Read current payment instructions.
var PaymentsInstructions = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}/payment-instructions",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PaymentsPrepare defines a signed POST request.
// Prepare payment instructions.
var PaymentsPrepare = Definition{
	Method:      "POST",
	Path:        "/private/exchange/orders/{order}/payment-instructions",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PaymentsStatus defines a signed GET request.
// Read payment progress.
var PaymentsStatus = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}/payment-status",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PaymentsReceipts defines a signed GET request.
// List payment receipt metadata.
var PaymentsReceipts = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}/receipts",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PaymentsAttachReceipt defines a signed POST request.
// Attach payment receipt.
var PaymentsAttachReceipt = Definition{
	Method:      "POST",
	Path:        "/private/exchange/orders/{order}/receipts",
	Signed:      true,
	KeyRequired: true,
	Body:        "multipart",
}

// VerificationForOrder defines a signed GET request.
// Show verification requirements for an order.
var VerificationForOrder = Definition{
	Method:      "GET",
	Path:        "/private/exchange/orders/{order}/verifications",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// VerificationSubmit defines a signed POST request.
// Submit verification data for an order.
var VerificationSubmit = Definition{
	Method:      "POST",
	Path:        "/private/exchange/orders/{order}/verifications/submit",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// VerificationRequirements defines a signed GET request.
// Show verification requirements for route or order.
var VerificationRequirements = Definition{
	Method:      "GET",
	Path:        "/private/verifications/requirements",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// VerificationIdentityForm defines a signed GET request.
// Read identity verification requirements.
var VerificationIdentityForm = Definition{
	Method:      "GET",
	Path:        "/private/verifications/identity",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// VerificationSubmitIdentity defines a signed POST request.
// Create identity verification.
var VerificationSubmitIdentity = Definition{
	Method:      "POST",
	Path:        "/private/verifications/identity",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// VerificationIdentity defines a signed GET request.
// Show identity verification.
var VerificationIdentity = Definition{
	Method:      "GET",
	Path:        "/private/verifications/identity/{verification}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// VerificationIdentityActions defines a signed GET request.
// Show identity verification actions.
var VerificationIdentityActions = Definition{
	Method:      "GET",
	Path:        "/private/verifications/identity/{verification}/actions",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// VerificationSubmitCard defines a signed POST request.
// Create card/account verification.
var VerificationSubmitCard = Definition{
	Method:      "POST",
	Path:        "/private/verifications/cards",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// VerificationCard defines a signed GET request.
// Show card/account verification.
var VerificationCard = Definition{
	Method:      "GET",
	Path:        "/private/verifications/cards/{verification}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// VerificationCardActions defines a signed GET request.
// Show card/account verification actions.
var VerificationCardActions = Definition{
	Method:      "GET",
	Path:        "/private/verifications/cards/{verification}/actions",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// FilesBegin defines a signed POST request.
// Create a one-time upload intent.
var FilesBegin = Definition{
	Method:      "POST",
	Path:        "/private/files/upload-intents",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// FilesStatus defines a signed GET request.
// Show upload intent status.
var FilesStatus = Definition{
	Method:      "GET",
	Path:        "/private/files/upload-intents/{intent}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// FilesCommit defines a signed POST request.
// Upload file into an intent.
var FilesCommit = Definition{
	Method:      "POST",
	Path:        "/private/files/upload-intents/{intent}/commit",
	Signed:      true,
	KeyRequired: false,
	Body:        "multipart",
}

// FilesAttachField defines a signed POST request.
// Upload an exchange field file.
var FilesAttachField = Definition{
	Method:      "POST",
	Path:        "/private/exchange/routes/{route}/fields/{group}/{field}/files",
	Signed:      true,
	KeyRequired: false,
	Body:        "multipart",
}

// AccountProfile defines a signed GET request.
// Current client profile.
var AccountProfile = Definition{
	Method:      "GET",
	Path:        "/private/client",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// AccountReviews defines a signed GET request.
// List published reviews.
var AccountReviews = Definition{
	Method:      "GET",
	Path:        "/private/reviews",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// AccountReview defines a signed POST request.
// Create review for own order.
var AccountReview = Definition{
	Method:      "POST",
	Path:        "/private/reviews",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// PartnersProfile defines a signed GET request.
// Partner profile and summary.
var PartnersProfile = Definition{
	Method:      "GET",
	Path:        "/private/partner",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PartnersStatistics defines a signed GET request.
// Partner aggregated statistics.
var PartnersStatistics = Definition{
	Method:      "GET",
	Path:        "/private/partner/statistics",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PartnersReferrals defines a signed GET request.
// Attracted clients list.
var PartnersReferrals = Definition{
	Method:      "GET",
	Path:        "/private/partner/referrals",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PartnersExchanges defines a signed GET request.
// Referral bonus exchanges.
var PartnersExchanges = Definition{
	Method:      "GET",
	Path:        "/private/partner/exchanges",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PayoutsMethods defines a signed GET request.
// Available partner payout methods and balance.
var PayoutsMethods = Definition{
	Method:      "GET",
	Path:        "/private/partner/payout-methods",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PayoutsList defines a signed GET request.
// Partner payout requests.
var PayoutsList = Definition{
	Method:      "GET",
	Path:        "/private/partner/payouts",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PayoutsGet defines a signed GET request.
// Show an owned partner payout request.
var PayoutsGet = Definition{
	Method:      "GET",
	Path:        "/private/partner/payouts/{payout}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// PayoutsRequest defines a signed POST request.
// Request a partner payout.
var PayoutsRequest = Definition{
	Method:      "POST",
	Path:        "/private/partner/payouts",
	Signed:      true,
	KeyRequired: true,
	Body:        "json",
}

// PayoutsPreview defines a signed POST request.
// Preview a partner payout.
var PayoutsPreview = Definition{
	Method:      "POST",
	Path:        "/private/partner/payouts/preview",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// SubscriptionsList defines a signed GET request.
// List webhook endpoints.
var SubscriptionsList = Definition{
	Method:      "GET",
	Path:        "/private/webhooks",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// SubscriptionsSubscribe defines a signed POST request.
// Create webhook endpoint.
var SubscriptionsSubscribe = Definition{
	Method:      "POST",
	Path:        "/private/webhooks",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// SubscriptionsTest defines a signed POST request.
// Create a test webhook event.
var SubscriptionsTest = Definition{
	Method:      "POST",
	Path:        "/private/webhooks/test",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// SubscriptionsGet defines a signed GET request.
// Show webhook endpoint.
var SubscriptionsGet = Definition{
	Method:      "GET",
	Path:        "/private/webhooks/{webhook}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// SubscriptionsUpdate defines a signed PATCH request.
// Update webhook endpoint.
var SubscriptionsUpdate = Definition{
	Method:      "PATCH",
	Path:        "/private/webhooks/{webhook}",
	Signed:      true,
	KeyRequired: false,
	Body:        "json",
}

// SubscriptionsUnsubscribe defines a signed DELETE request.
// Delete webhook endpoint.
var SubscriptionsUnsubscribe = Definition{
	Method:      "DELETE",
	Path:        "/private/webhooks/{webhook}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// SubscriptionsRotateSecret defines a signed POST request.
// Rotate webhook signing secret.
var SubscriptionsRotateSecret = Definition{
	Method:      "POST",
	Path:        "/private/webhooks/{webhook}/rotate-secret",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// NotificationsEvents defines a signed GET request.
// List webhook events.
var NotificationsEvents = Definition{
	Method:      "GET",
	Path:        "/private/webhooks/events",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// NotificationsEvent defines a signed GET request.
// Show webhook event.
var NotificationsEvent = Definition{
	Method:      "GET",
	Path:        "/private/webhooks/events/{event}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// NotificationsDeliveries defines a signed GET request.
// List webhook delivery attempts.
var NotificationsDeliveries = Definition{
	Method:      "GET",
	Path:        "/private/webhooks/deliveries",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// NotificationsDelivery defines a signed GET request.
// Show webhook delivery attempt.
var NotificationsDelivery = Definition{
	Method:      "GET",
	Path:        "/private/webhooks/deliveries/{delivery}",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}

// NotificationsRetry defines a signed POST request.
// Retry webhook delivery attempt.
var NotificationsRetry = Definition{
	Method:      "POST",
	Path:        "/private/webhooks/deliveries/{delivery}/retry",
	Signed:      true,
	KeyRequired: false,
	Body:        "none",
}
