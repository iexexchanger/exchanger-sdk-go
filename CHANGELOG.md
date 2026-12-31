# Changelog

## v0.2.1 — 2026-12-31

- `UploadedFile.Name` now reads `original_name` from the server. `UploadedFile.Checksum` exposes the SHA-256 digest when available.
- Upload responses must match the requested verification purpose or reservation. A commit with a different file size or an unfinished upload now raises a protocol error.
- Payment status rejects a confirmation flag that disagrees with its timestamp or a confirmation time without a valid date and time zone.
- The [integration guide](docs/workflows.md) covers upload recovery, provider confirmation and how to handle HTTP 409 during concurrent writes.

**Compatibility.** If you construct `UploadedFile` with positional literals, switch to named fields to accommodate `Checksum`. If you store the struct as JSON, the filename key has changed from `name` to `original_name`.

## v0.2.0 — 2026-12-31

`exchanger.New` now returns a client with 14 typed resources covering all 79 Public API v3 operations. Share the client across goroutines and pass a separate context to each checkout, import or background job.

### Breaking changes

Use Go 1.26 or later. The module depends only on the Go standard library.

Keep the existing module path and `exchanger.New` constructor. Update your `Config` fields and access resources directly on the client.

| Task | 0.1.x | 0.2.0 |
| --- | --- | --- |
| Configuration | `Origin`, `BearerToken`, `HMACSecret` | `BaseURL`, `APIKey`, `Secret` |
| Check credentials | `client.Platform().PrivatePing(ctx)` | `client.System.Authenticate(ctx)` |
| Submit a saved order | `client.Orders().CreateRaw(ctx, body, key)` | `client.Exchange.SubmitJSON(ctx, body, key)` |
| Read a response | `reply.Result`, `reply.Metadata` | `reply.Data`, `reply.Meta` |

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

## v0.1.0 — 2026-12-05

- Added nine executable examples covering health checks, catalogs, quotes, orders, partner balances, preflight, and bounded webhook verification.
- Redacted client credentials from common formatting, structured logging, and JSON serialization of `Config`.
- Made the response body limit configurable with a 16 MiB default and an independent JSON token budget before typed decoding.
- Enforced the response byte limit on gzip wire bytes before decompression as well as on decoded JSON bytes, including empty gzip members and headers.
- Restricted opt-in plaintext origins to numeric loopback IP addresses so DNS resolution cannot redirect signed requests away from the local machine.
- Bounded configured and per-request locale headers to 64 ASCII bytes and validated optional headers before JSON encoding or upload hashing.
- Enforced the API's 100-item page maximum before typed decoding for wrapped webhook event, delivery, and order receipt results.
- Bounded unauthenticated webhook header count, bytes, and event type length before normalization and signature verification.
- Redacted sensitive request DTOs, query filters, request options, and uploads from routine Go formatting and direct structured log attributes while preserving exact request serialization.
- Redacted generic JSON serialization of URL queries, request options, and multipart uploads without changing their signed URL, header, or file bytes.
- Bounded each response array to 10,000 items by default before decoding, with a configurable increase for large unpaginated catalogs, and enforced the API's 100-item limit before allocating paginated typed results.
- Bounded query parameter count and encoded size before URL escaping, sorting, or joining; each limit can be configured for larger installations.
- Limited opaque path identifiers to 2 KiB and complete escaped API paths to 8 KiB before building or sending requests.
- Avoided copying long query paths for omitted branches and bounded cumulative query traversal work.
- Redacted one-time webhook signing secrets from endpoint formatting, structured logs, and JSON; secret receipts omit raw result JSON while retaining explicit secret access.
- Redacted webhook destination URLs from endpoint diagnostics and omitted raw result JSON for endpoint reads and updates, while retaining explicit typed URL access.
- Closed incompatible numeric and string `fmt` verb leaks for configuration, webhook endpoints, and webhook verifiers; configuration diagnostics also omit origin, locale, and transport to avoid exposing encoded credentials.
- Protected root, service, and internal HTTP client diagnostics from recursively formatting stored API credentials.
- Bounded multipart uploads before request buffering and signing, with a configurable 64 MiB default that accommodates route-field files.
- Bounded raw and typed JSON requests before copying or encoding; order recovery JSON uses the same default limit with an explicit larger-limit option.
- Counted mandatory scalar, key, quote, and collection bytes during JSON preflight so broad primitive inputs cannot consume encoder resources under a small configured limit.
- Removed sensitive query values from retained HTTP transport errors while preserving their underlying cause for error matching.
- Removed server-supplied code, message, and details from routine `APIError` formatting, structured logs, and JSON diagnostics; raw fields remain available for explicit application handling.
- Redacted response metadata and transport causes from routine `ProtocolError` and `TransportError` formatting, structured logs, and JSON while retaining explicit metadata and error unwrapping.
- Rejected null success results and incomplete order or payout write receipts as protocol errors with HTTP metadata.
- Rejected incomplete order, quote, route, and payment reads so malformed success envelopes cannot masquerade as usable results.
- Checked partner payout methods, previews, payouts, statistics, and account profile identity or money fields before returning successful reads.
- Rejected webhook creation and secret-rotation receipts without a usable endpoint identity and one-time signing secret.
- Rejected receipt-upload acknowledgements without a durable receipt ID.
- Checked receipt pages for a present continuation cursor and durable receipt IDs while allowing an empty final page.
- Validated webhook subscription, event, delivery, test, and deletion results while retaining valid empty collections and legacy delivery records.
- Added focused checks for required identity, state, money, and wrapper fields in exchange, partner, account, verification, and platform results.
- Verified webhook status numbers exactly and rejected fractional statuses that previously could round to an integer.
- Added an early configurable webhook body limit with a 1 MiB default and documented bounded ingress reads.
- Documented the default 24-hour, configurable server retention for webhook create and secret-rotation idempotency receipts.

- Added a Go client for public and HMAC v2 authenticated pings with typed results, response metadata and API errors.
- Added local HTTP contract tests and an opt-in smoke test for a test installation.

- Covered all 79 HTTP operations across the platform, exchange, orders, verification, account, partner and webhook services.
- Added exact-byte request signing for nested query parameters, JSON, and single-file multipart uploads.
- Added caller-owned idempotency for order creation, receipt uploads and partner payouts, with replay metadata on responses.
- Added an independent incoming webhook verifier and a shared fixture signed by the API server.
- Added coverage checks against the pinned OpenAPI operation registry and an opt-in isolated sandbox scenario.
