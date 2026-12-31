# API reference

[Quick start](../README.md) · [Integration guide](workflows.md)

Paths are relative to `/api/v3`. Signed requests use a bearer token and HMAC v2.
When several scopes appear, any one is sufficient. **Key** marks a required caller-owned
idempotency key. Keep that key and the original input together before the first attempt.

[System](#system) · [Registry](#registry) · [Catalog](#catalog) · [Exchange](#exchange) · [Orders](#orders) · [History](#history) · [Payments](#payments) · [Verification](#verification) · [Files](#files) · [Account](#account) · [Partners](#partners) · [Payouts](#payouts) · [Subscriptions](#subscriptions) · [Notifications](#notifications)

## System

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.System.Check` | Public health ping<br>`GET /ping` | — | Public |
| `client.System.Authenticate` | Authenticated health ping<br>`GET /private/ping` | — | Signed |
| `client.System.Health` | Current client API health<br>`GET /private/health/client` | — | `public-api:client:health:read`<br>`public-api:client:read` |
| `client.System.Scopes` | List public API scopes<br>`GET /private/scopes` | — | `public-api:scopes:read` |
| `client.System.Usage` | API usage, quota and billing summary<br>`GET /private/usage` | — | `public-api:usage:read` |

## Registry

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Registry.PublicContracts` | Public contract version registry<br>`GET /public/contracts` | — | Public |
| `client.Registry.PublicContract` | Show one public contract version<br>`GET /public/contracts/{contract}` | — | Public |
| `client.Registry.PublicSchemas` | Public JSON Schema registry<br>`GET /public/schemas` | — | Public |
| `client.Registry.PublicSchema` | Show one JSON Schema<br>`GET /public/schemas/{schema}` | — | Public |
| `client.Registry.Contracts` | Authenticated contract version registry<br>`GET /private/contracts` | — | `public-api:contracts:read`<br>`public-api:scopes:read` |
| `client.Registry.Contract` | Show authenticated contract version<br>`GET /private/contracts/{contract}` | — | `public-api:contracts:read`<br>`public-api:scopes:read` |
| `client.Registry.Schemas` | Authenticated JSON Schema registry<br>`GET /private/schemas` | — | `public-api:schemas:read`<br>`public-api:contracts:read` |
| `client.Registry.Schema` | Show authenticated JSON Schema<br>`GET /private/schemas/{schema}` | — | `public-api:schemas:read`<br>`public-api:contracts:read` |

## Catalog

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Catalog.PaymentSystems` | List active payment systems<br>`GET /private/exchange/payment-systems` | — | `public-api:exchange:routes:read` |
| `client.Catalog.Routes` | List active exchange routes<br>`GET /private/exchange/routes` | — | `public-api:exchange:routes:read` |
| `client.Catalog.Route` | Show active exchange route<br>`GET /private/exchange/routes/{route}` | — | `public-api:exchange:routes:read` |
| `client.Catalog.Resolve` | Show exchange route details by currency pair<br>`GET /private/exchange/routes/details` | — | `public-api:exchange:routes:read` |
| `client.Catalog.Details` | Show exchange route details by id<br>`GET /private/exchange/routes/{route}/details` | — | `public-api:exchange:routes:read` |
| `client.Catalog.Capabilities` | Show route capability matrix by id<br>`GET /private/exchange/routes/{route}/capabilities` | — | `public-api:exchange:capabilities:read`<br>`public-api:exchange:routes:read` |
| `client.Catalog.PairDetails` | Show exchange route details by selected currency pair ids<br>`GET /private/exchange/routes/{from}/{to}/details` | — | `public-api:exchange:routes:read` |
| `client.Catalog.PairCapabilities` | Show route capability matrix by selected currency pair ids<br>`GET /private/exchange/routes/{from}/{to}/capabilities` | — | `public-api:exchange:capabilities:read`<br>`public-api:exchange:routes:read` |

## Exchange

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Exchange.Quote` | Preview exchange calculation<br>`POST /private/exchange/quotes` | JSON | `public-api:exchange:quotes:read` |
| `client.Exchange.Simulate` | Simulate exchange order creation without writing tasks<br>`POST /private/sandbox/exchange/orders/simulate` | JSON | `public-api:sandbox:run` |
| `client.Exchange.Preflight` | Validate an exchange order before creation<br>`POST /private/exchange/orders/preflight` | JSON | `public-api:exchange:preflight:read`<br>`public-api:exchange:quotes:read` |
| `client.Exchange.Submit` | Create exchange order<br>`POST /private/exchange/orders` | JSON | `public-api:exchange:orders:create`<br>**Key** |

## Orders

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Orders.Find` | Show current client exchange order<br>`GET /private/exchange/orders/{order}` | — | `public-api:orders:detail:read`<br>`public-api:orders:read` |
| `client.Orders.CancelByDelete` | Cancel current client exchange order<br>`DELETE /private/exchange/orders/{order}` | — | `public-api:exchange:orders:cancel` |
| `client.Orders.Status` | Show compact order status<br>`GET /private/exchange/orders/{order}/status` | — | `public-api:orders:detail:read`<br>`public-api:orders:read` |
| `client.Orders.Actions` | Show order state machine and allowed actions<br>`GET /private/exchange/orders/{order}/actions` | — | `public-api:exchange:orders:actions:read`<br>`public-api:orders:detail:read`<br>`public-api:orders:read` |
| `client.Orders.Confirm` | Confirm payment or mark order unpaid<br>`POST /private/exchange/orders/{order}/confirm` | JSON | `public-api:exchange:orders:confirm` |
| `client.Orders.Cancel` | Cancel current client exchange order<br>`POST /private/exchange/orders/{order}/cancel` | — | `public-api:exchange:orders:cancel` |
| `client.Orders.Summary` | Read a compact order status<br>`GET /private/exchange/orders/{order}/status-summary` | — | `public-api:orders:detail:read`<br>`public-api:orders:read` |

## History

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.History.PublicStatuses` | Public order status dictionary<br>`GET /public/orders/statuses` | — | Public |
| `client.History.Statuses` | Order status dictionary<br>`GET /private/orders/statuses` | — | `public-api:orders:statuses:read`<br>`public-api:orders:read` |
| `client.History.List` | List current client orders<br>`GET /private/orders` | — | `public-api:orders:read` |
| `client.History.Get` | Show one current client order<br>`GET /private/orders/{order}` | — | `public-api:orders:detail:read`<br>`public-api:orders:read` |

## Payments

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Payments.Instructions` | Read current payment instructions<br>`GET /private/exchange/orders/{order}/payment-instructions` | — | `public-api:exchange:payment-instructions:read` |
| `client.Payments.Prepare` | Prepare payment instructions<br>`POST /private/exchange/orders/{order}/payment-instructions` | — | `public-api:exchange:payment-instructions:write` |
| `client.Payments.Status` | Read payment progress<br>`GET /private/exchange/orders/{order}/payment-status` | — | `public-api:exchange:payment-instructions:read` |
| `client.Payments.Receipts` | List payment receipt metadata<br>`GET /private/exchange/orders/{order}/receipts` | — | `public-api:files:read` |
| `client.Payments.AttachReceipt` | Attach payment receipt<br>`POST /private/exchange/orders/{order}/receipts` | File | `public-api:files:write`<br>**Key** |

## Verification

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Verification.ForOrder` | Show verification requirements for an order<br>`GET /private/exchange/orders/{order}/verifications` | — | `public-api:verifications:read`<br>`public-api:orders:detail:read` |
| `client.Verification.Submit` | Submit verification data for an order<br>`POST /private/exchange/orders/{order}/verifications/submit` | JSON | `public-api:verifications:write` |
| `client.Verification.Requirements` | Show verification requirements for route or order<br>`GET /private/verifications/requirements` | — | `public-api:verifications:read`<br>`public-api:exchange:routes:read` |
| `client.Verification.IdentityForm` | Read identity verification requirements<br>`GET /private/verifications/identity` | — | `public-api:verifications:read` |
| `client.Verification.SubmitIdentity` | Create identity verification<br>`POST /private/verifications/identity` | JSON | `public-api:verifications:write` |
| `client.Verification.Identity` | Show identity verification<br>`GET /private/verifications/identity/{verification}` | — | `public-api:verifications:read` |
| `client.Verification.IdentityActions` | Show identity verification actions<br>`GET /private/verifications/identity/{verification}/actions` | — | `public-api:verifications:read` |
| `client.Verification.SubmitCard` | Create card/account verification<br>`POST /private/verifications/cards` | JSON | `public-api:verifications:write` |
| `client.Verification.Card` | Show card/account verification<br>`GET /private/verifications/cards/{verification}` | — | `public-api:verifications:read` |
| `client.Verification.CardActions` | Show card/account verification actions<br>`GET /private/verifications/cards/{verification}/actions` | — | `public-api:verifications:read` |

## Files

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Files.Begin` | Create a one-time upload intent<br>`POST /private/files/upload-intents` | JSON | `public-api:files:write` |
| `client.Files.Status` | Show upload intent status<br>`GET /private/files/upload-intents/{intent}` | — | `public-api:files:read`<br>`public-api:files:write` |
| `client.Files.Commit` | Upload file into an intent<br>`POST /private/files/upload-intents/{intent}/commit` | File | `public-api:files:write` |
| `client.Files.AttachField` | Upload an exchange field file<br>`POST /private/exchange/routes/{route}/fields/{group}/{field}/files` | File | `public-api:files:write` |

## Account

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Account.Profile` | Current client profile<br>`GET /private/client` | — | `public-api:client:read` |
| `client.Account.Reviews` | List published reviews<br>`GET /private/reviews` | — | `public-api:reviews:read` |
| `client.Account.Review` | Create review for own order<br>`POST /private/reviews` | JSON | `public-api:reviews:write` |

## Partners

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Partners.Profile` | Partner profile and summary<br>`GET /private/partner` | — | `public-api:partner:read` |
| `client.Partners.Statistics` | Partner aggregated statistics<br>`GET /private/partner/statistics` | — | `public-api:partner:statistics:read` |
| `client.Partners.Referrals` | Attracted clients list<br>`GET /private/partner/referrals` | — | `public-api:partner:referrals:read` |
| `client.Partners.Exchanges` | Referral bonus exchanges<br>`GET /private/partner/exchanges` | — | `public-api:partner:exchanges:read` |

## Payouts

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Payouts.Methods` | Available partner payout methods and balance<br>`GET /private/partner/payout-methods` | — | `public-api:partner:payouts:read` |
| `client.Payouts.List` | Partner payout requests<br>`GET /private/partner/payouts` | — | `public-api:partner:payouts:read` |
| `client.Payouts.Get` | Show an owned partner payout request<br>`GET /private/partner/payouts/{payout}` | — | `public-api:partner:payouts:read` |
| `client.Payouts.Request` | Request a partner payout<br>`POST /private/partner/payouts` | JSON | `public-api:partner:payouts:create`<br>**Key** |
| `client.Payouts.Preview` | Preview a partner payout<br>`POST /private/partner/payouts/preview` | JSON | `public-api:partner:payouts:read` |

## Subscriptions

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Subscriptions.List` | List webhook endpoints<br>`GET /private/webhooks` | — | `public-api:webhooks:read` |
| `client.Subscriptions.Subscribe` | Create webhook endpoint<br>`POST /private/webhooks` | JSON | `public-api:webhooks:write` |
| `client.Subscriptions.Test` | Create a test webhook event<br>`POST /private/webhooks/test` | JSON (optional) | `public-api:webhooks:write` |
| `client.Subscriptions.Get` | Show webhook endpoint<br>`GET /private/webhooks/{webhook}` | — | `public-api:webhooks:read` |
| `client.Subscriptions.Update` | Update webhook endpoint<br>`PATCH /private/webhooks/{webhook}` | JSON | `public-api:webhooks:write` |
| `client.Subscriptions.Unsubscribe` | Delete webhook endpoint<br>`DELETE /private/webhooks/{webhook}` | — | `public-api:webhooks:write` |
| `client.Subscriptions.RotateSecret` | Rotate webhook signing secret<br>`POST /private/webhooks/{webhook}/rotate-secret` | — | `public-api:webhooks:write` |

## Notifications

| Method | Operation | Request body | Access |
| --- | --- | --- | --- |
| `client.Notifications.Events` | List webhook events<br>`GET /private/webhooks/events` | — | `public-api:webhooks:deliveries:read`<br>`public-api:webhooks:read` |
| `client.Notifications.Event` | Show webhook event<br>`GET /private/webhooks/events/{event}` | — | `public-api:webhooks:deliveries:read`<br>`public-api:webhooks:read` |
| `client.Notifications.Deliveries` | List webhook delivery attempts<br>`GET /private/webhooks/deliveries` | — | `public-api:webhooks:deliveries:read`<br>`public-api:webhooks:read` |
| `client.Notifications.Delivery` | Show webhook delivery attempt<br>`GET /private/webhooks/deliveries/{delivery}` | — | `public-api:webhooks:deliveries:read`<br>`public-api:webhooks:read` |
| `client.Notifications.Retry` | Retry webhook delivery attempt<br>`POST /private/webhooks/deliveries/{delivery}/retry` | — | `public-api:webhooks:deliveries:retry`<br>`public-api:webhooks:write` |
