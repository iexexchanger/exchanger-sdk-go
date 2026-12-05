# Changelog

## Unreleased

- Added a Go client for public and HMAC v2 authenticated pings with typed results, response metadata and API errors.
- Added local HTTP contract tests and an opt-in smoke test for a test installation.

- Covered all 79 HTTP operations across the platform, exchange, orders, verification, account, partner and webhook services.
- Added exact-byte request signing for nested query parameters, JSON, and single-file multipart uploads.
- Added caller-owned idempotency for order creation, receipt uploads and partner payouts, with replay metadata on responses.
- Added an independent incoming webhook verifier and a shared fixture signed by the iEXExchanger server implementation.
- Added coverage checks against the pinned OpenAPI operation registry for all published HTTP operations.
