# Changelog

## v0.3.0 — 2026-12-31

This release covers all 73 operations in OpenAPI 5.0.0. The base path remains `/api/v3`. Upgrade the server and client together.

Use a distinct idempotency key for each new order, receipt or payout. When retrying the same operation, reuse its key and original request bytes. See [Recover a write after a timeout](docs/workflows.md#recover-a-write-after-a-timeout).

### Breaking changes

- Read a complete order with `client.Orders.Find` or poll `client.Orders.Summary` for a compact status. Use `Preflight.Allowed` to decide whether to submit the order.
- Pass a single `Selector` to `Catalog.Resolve` or `Catalog.Capabilities` for lookups by route ID or currency pair. `Catalog.Resolve` returns `OperationContract` directly, with form rules and checkout endpoints together in `Data.Contract`.
- Quotes and orders accept `"fixed"` or `"floating"` as the rate mode. Omit `type_rate` or use JSON `null` for the route default. Numeric codes fail validation even in saved requests.
- `ExchangeRouteRate` exposes `Selectable`, `Default`, `Course` and a map of fees by mode. The quote and base rate maps preserve each mode’s value and display text. Route capabilities retain optional fee modes, defaults and descriptions. The resolved operation contract includes the optional rate description.
- Read optional quote rate values, display labels and sources through pointers. An absent value remains nil. `BaseRate.Available` preserves an omitted flag as nil and an explicit false as a pointer to false. Invalid decimal amounts and incomplete fee selections return a protocol error with response metadata.
- Typed and saved orders enforce the same limits on currency codes, promotions, accounts, devices, country and fee selections. Replay rejects a zero city ID and null checkbox answers before transmission.
- Select up to 128 fees for quotes and orders. A longer list is rejected before sending the request, including on replay.
- Provide an order reference or currency ID for standalone card checks. An order-linked card submission can rely on the order in the request path.
- Upload reservations require a verification purpose. Supplied size limits start at 1024 bytes. Resource bindings, field keys and extensions are checked locally. An order upload requires a nonblank resource ID.
- API failures require an explicit `error.details` object or JSON null. Missing or malformed details return a protocol error with the server trace.
- Quotes expose rates, selected fees and the fee catalog directly. The response no longer includes a copy of the server's storage fields.
- Use `client.Orders.Cancel()` for cancellation. The API accepts only `POST /private/exchange/orders/{order}/cancel`.
- For quotes and orders, select a route by `route_id` or supply both currency sides. Identify each side by its currency ID or code.
- Build forms from each route field’s canonical key. The typed schema omits alternate input names that cannot be submitted.
- Use the upload UUID for file status, commits and verification forms. Identity lookups require the public reference returned by the manual verification service.
- Select verification requirements by exactly one order, route or complete payment system pair. Identity submissions require at least one answer or document field.
- Identity results expose the submission status and review. Lookups verify that the response belongs to the requested submission.
- Use `APIError.Code` for API decisions and `UploadedFile.OriginalName` for the name of a verification document.
- Saved orders require exact JSON field names. Valid requests retain the original bytes and the server-issued snapshot.
- Webhook subscriptions validate names, HTTPS destinations, event lists, statuses and the v2 protocol before dispatch. Receiver, event and delivery references must be UUIDs in request paths, delivery filters and targeted webhook tests.
- Webhook responses check the payload and signature versions when present.

### Examples

- The route form example rejects null answers before reading the catalog. An empty string remains a valid text choice.

## v0.2.1 — 2026-12-31

- Verification upload results include the original filename and the SHA-256 digest when available.
- Upload responses must match the requested verification purpose or reservation. A commit with a different file size or an unfinished upload now raises a protocol error.
- Payment status rejects a confirmation flag that disagrees with its timestamp or a confirmation time without a valid date and time zone.
- The [integration guide](docs/workflows.md) covers upload recovery, provider confirmation and how to handle HTTP 409 during concurrent writes.

## v0.2.0 — 2026-12-31

`exchanger.New` now returns a client with 14 typed resources covering all 79 Public API v3 operations. Share the client across goroutines and pass a separate context to each checkout, import or background job.

### Working with the API

- Pass decimal strings to `Exchange.Quote` and carry its snapshot into `Exchange.Preflight` to check the form before committing an order.
- Use `Exchange.Submit` for typed input. For recovery, save the bytes from `OrderInput.JSON()` and reuse them with the same operation key in `Exchange.SubmitJSON`.
- Range over `client.History.Pages(ctx, query, maxPages)` to limit an import. Breaking out of the loop stops further requests.
- Use `webhook.New(secret)` to verify incoming v2 events in a handler that has no REST credentials.

### Validation and recovery

- Page traversal stops when a continuation changes the ordering or fails to advance.
- Order recovery preserves numeric rate selectors. The SDK checks that quotes, order amounts and payout decisions match the request.
- Webhook verification accepts new envelope fields and validates the signed event type, creation time and test marker.
- Saved payout requests reject unknown fields. An omitted or null amount still requests the full balance. The client checks the currency when present and accepts historical receipts with a null currency.
- Verification lookups require an order, a route or both payment systems.

See the [integration guide](docs/workflows.md) for the full workflow. This version is released under the [MIT License](LICENSE).

[Earlier releases](https://github.com/iexexchanger/exchanger-sdk-go/releases)
