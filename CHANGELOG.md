# Changelog

## Unreleased

### Breaking changes

- For quotes and orders, select a route by `route_id` or supply both currency sides. Identify each side by its currency ID or code.
- Build forms from each route field’s canonical key. The typed schema omits alternate input names that cannot be submitted.
- Use the upload UUID for file status, commits and verification forms. Identity lookups require the public reference returned by the manual verification service.
- Identity results expose the submission status and review. Lookups verify that the response belongs to the requested submission.
- Use `APIError.Code` for API decisions and `UploadedFile.OriginalName` for the name of a verification document.
- Saved orders require exact JSON field names. Valid requests retain the original bytes and the server-issued snapshot.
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
