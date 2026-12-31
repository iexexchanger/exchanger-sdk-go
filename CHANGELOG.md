# Changelog

## Unreleased · 0.2.0

- Released the SDK under the [MIT License](LICENSE).
- Built a new client with fourteen resources over one shared connection. The [integration guide](docs/workflows.md) covers configuration, checkout, recovery and incoming events.
- Bound all 79 Public API operations to a native catalog generated from OpenAPI. Each operation owns its route template, authentication, body format and operation key policy.
- Introduced typed requests, result models, structured failures and tracing metadata. Monetary inputs preserve decimal precision and route snapshots carry the published form revision.
- Added bounded page traversal, standalone webhook verification and explicit recovery for saved writes.
- Reject unknown fields in saved payouts before submission. Omitted or null amounts still request the full balance.
- Verify the destination currency when a payout receipt supplies one. Historical receipts can still have a null currency.
- Stop pagination when a continuation changes the original ordering or fails to advance.
- Check that a verification lookup includes an order, a route or both payment systems before sending it.
- Preserve numeric rate selectors on order recovery and check that quotes, order amounts and payout decisions match the requested operation.
- Accept new webhook envelope fields while checking the signed event type, creation time and test marker before dispatch.
- Added eleven executable examples and public distribution checks. The API in this release requires updating application code before upgrading.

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
