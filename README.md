# iEXExchanger Go SDK

HTTP client for all 79 iEXExchanger v3 API operations and incoming v2 webhooks. Requires Go 1.26 or later. [Operations by public method](testdata/contract/coverage.json) · [Executable examples](examples/README.md) · [Russian quickstart](docs/quickstart.ru.md)

## Install

After the `v0.1.0` release tag is published, add the SDK to your module:

```sh
go get github.com/iexexchanger/exchanger-sdk-go@v0.1.0
```

## Check API availability

Use the installation origin, for example `https://exchange.example`. The SDK adds the `/api/v3` prefix. Construct a client once and share it across requests.

```go
package main

import (
	"context"
	"log"
	"os"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

func main() {
	client, err := exchanger.New(exchanger.Config{
		Origin:      os.Getenv("IEX_SDK_ORIGIN"),
		BearerToken: os.Getenv("IEX_SDK_BEARER_TOKEN"),
		HMACSecret:  os.Getenv("IEX_SDK_HMAC_SECRET"),
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	public, err := client.Platform().Ping(ctx)
	if err != nil {
		log.Fatal(err)
	}

	private, err := client.Platform().PrivatePing(ctx)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("public status=%s, private status=%s, site=%s, server time=%s, request=%s",
		public.Result.Status, private.Result.Status, private.Result.SiteName,
		private.Result.Time, private.Metadata.RequestID)
}
```

A public-only client can leave both credential fields empty. Public ping omits credentials even when they are configured. Private ping pairs the Bearer token with a fresh HMAC v2 signature. For a local HTTP sandbox, set `AllowInsecureLoopback` and use a numeric loopback origin such as `http://127.0.0.1:8000` or `http://[::1]:8000`. Plaintext `http://localhost` is rejected because its DNS result could change after validation.

Configured and per-request locales are limited to 64 ASCII bytes, with alphanumeric subtags separated by single hyphens or underscores. Invalid locale and correlation headers fail before the SDK encodes or hashes a request body.

The SDK uses a configurable timeout and stops at redirects. Its default signed transport uses a fresh HTTP/1.1 connection per request to prevent transparent replay after the request may have been sent. A custom `Transport` must preserve signed requests and their destination and avoid retries after ambiguous failures. If it decompresses responses itself, it must enforce a compressed wire-byte limit before doing so.

`Config.MaxResponseBytes` independently bounds compressed wire bytes and decoded response bytes before JSON decoding. The default is 16 MiB. The SDK explicitly requests gzip and decodes it within both limits; raise the value only when a larger catalog or its compressed body is expected and the application has enough memory. `Config.MaxResponseTokens` defaults to 100,000 JSON collection, key, and value tokens. `Config.MaxResponseArrayItems` defaults to 10,000 elements in each individual JSON array and is checked before envelope or typed decoding. Raise it when an installation legitimately returns larger unpaginated catalogs or metadata arrays; the byte and token limits still apply. Paginated list methods also reject result pages above the API maximum of 100 items before allocating typed slices. An over-limit response returns `*api.ProtocolError` with available HTTP metadata.

`Config.MaxUploadBytes` bounds each file before the SDK constructs and signs its multipart request. The default is 64 MiB, covering the JPcoin route-field maximum of 50 MB while other upload endpoints normally allow 10 MB. Lower it to match an installation's policy or raise it only when that installation accepts larger files and the caller has enough memory. An oversized upload returns `*api.RequestError` before a request is sent. Keep the file bytes unchanged until the call returns.

`Config.MaxRequestBytes` bounds JSON requests before encoding or copying their body. The default is 4 MiB. Preflight counts mandatory scalar, key, quote, and collection bytes so broad primitive arrays and maps also fail before the encoder builds them. Dynamic request fields accept JSON-native maps, slices, arrays, scalar values, and bounded `json.RawMessage`; arbitrary Go structs and custom JSON or text marshalers are rejected before encoding because their output and field selection cannot be bounded safely. The SDK's own typed request models remain supported. `OrderRequest.JSON()` uses the same default; use `JSONWithLimit` with a larger positive limit only if the client is configured with an equally large `MaxRequestBytes`. Oversized, unsupported, or overly complex JSON returns `*api.RequestError` before network dispatch.

Query construction is bounded before URL escaping, sorting, or joining. `Config.MaxQueryPairs` defaults to 1,024 flattened parameters and `Config.MaxQueryBytes` to 64 KiB of encoded query text. Increase either limit only when the installation and its HTTP front end accept larger query strings. Over-limit queries return `*api.RequestError` before a request is sent.

Opaque identifiers in API paths are limited to 2 KiB of raw bytes, and the complete escaped API path is limited to 8 KiB. Larger values return `*api.RequestError` locally before a request is sent.

`Config` redacts the bearer token, HMAC secret, origin, locale, and transport in ordinary `fmt` diagnostics, incompatible numeric and string verbs, `slog`, and JSON. Root and service clients also hide their internal executors during formatting. Origin and locale are omitted because invalid values may contain encoded credentials. Go's `fmt` handles invalid `%p` on struct values such as `Config` or `APIError`, and invalid `%w` in `Sprintf`, before calling a custom formatter; do not use those formats on SDK values or log exported credential fields separately. Use `fmt.Errorf("%w", err)` when wrapping an error. JSON serialization intentionally cannot persist credentials: load them from a secret store when constructing a new client.

Request values, including `api.Query`, `api.RequestOptions`, `api.Upload`, payment and verification inputs, and webhook subscription inputs, redact their fields in ordinary `fmt` output and direct `slog` attributes. Generic `json.Marshal` also redacts `api.Query`, `api.RequestOptions`, and `api.Upload`: the SDK reads them directly for URL parameters, headers, and multipart bytes. JSON body DTOs still serialize their original fields for exact API requests, so treat their JSON as sensitive. A surrounding struct passed to `slog` may JSON-encode nested body DTOs and expose their values. Use ordinary maps for dynamic JSON body fields instead of embedding `api.Query`, `api.RequestOptions`, or `api.Upload`; the SDK rejects those types as unsupported JSON marshalers. The same invalid `%p` and `%w` formatting caveat applies to request values.

Transport failures retain the underlying cause for `errors.Is` and `errors.As` without exposing signed request query values in diagnostic errors.

Use `errors.As` with `*api.APIError` for API codes and error details, `*api.ProtocolError` for an invalid API response, and `*api.TransportError` for network failures. Response metadata includes request ID, correlation ID, server timestamp, HTTP status and the original `Retry-After` header when present.

Treat `api.Response.Result`, `RawResult`, and explicit `json.Marshal(response)` as sensitive response data. Payment instructions can contain checkout URLs and account details, and file-upload results can contain one-time tokens. Log selected metadata instead of whole responses.

`APIError.Error()` returns fixed text and the numeric HTTP status. `fmt`, `slog`, and JSON diagnostics omit server-supplied code, message, details, and metadata payloads, which could echo credentials or customer data. The exported fields retain their original values for explicit application handling.

`ProtocolError` and `TransportError` also omit response metadata and wrapped transport causes from routine `fmt`, `slog`, and JSON diagnostics. Their exported `Metadata` fields and `TransportError.Unwrap()` remain available when an application deliberately needs that detail.

## Exchange and payment

Use `Exchange()` for payment systems, routes, capabilities, quotes and simulation. Use `Orders()` for preflight, execution, payment instructions, payment status and receipts. Successful calls return typed results and the original result JSON as `RawResult`, except webhook endpoint responses from `List`, `Get`, `Create`, `Update`, and `RotateSecret`. Their raw JSON is omitted because it may contain a one-time signing secret or a destination URL query credential.

```go
quoteInput := exchange.QuoteRequest{RouteID: routeID, Amount: "10"}
quote, err := client.Exchange().Quote(ctx, quoteInput)
if err != nil {
    return err
}

input := exchange.OrderRequest{
    QuoteRequest: quoteInput, Snapshot: quote.Result.Snapshot,
    FromRequisite: fromRequisite, ToRequisite: toRequisite,
}
preflight, err := client.Orders().Preflight(ctx, input)
if err != nil {
    return err
}
if !preflight.Result.Preflight.CanCreateOrder {
    return errors.New("preflight declined the order")
}

body, err := input.JSON()
if err != nil {
    return err
}
// Persist body and operationKey together before calling CreateRaw.
created, err := client.Orders().CreateRaw(ctx, body, operationKey)
```

Import `github.com/iexexchanger/exchanger-sdk-go/api/exchange` for exchange models. Reuse the saved body and key after an ambiguous failure. For receipts, reuse the exact file bytes, filename and media type. `Metadata.IdempotencyReplayed` identifies a replay even when the saved response body still contains the original operation flags. Payment confirmation and provider-confirmed payment are separate fields.

Pass `api.Query` with nested filters to list operations. With cursor pagination, retain the filters and sort and use the server's `Metadata.Pagination.NextCursor`. Receipts return their own after-ID continuation. Use `api.RequestOptions` for a per-request locale, correlation ID, or an optional write key.

## Verification, partner and webhooks

- `Verification()` handles order, identity and card verification, including one-file upload intents.
- `Partner()` handles balance, exchanges, referrals and payouts. An omitted payout amount selects the available balance. Supply an exact decimal string and a durable operation key when recording a payout for a specific amount.
- `Account()` exposes the integration's customer profile and reviews.
- `Webhooks()` manages subscriptions and delivery history. `Create` and `RotateSecret` return the one-time secret through `response.Result.Endpoint.SigningSecret()`; store it securely. Endpoint-bearing responses omit `RawResult`, and ordinary endpoint and verifier formatting, structured logging, and JSON serialization redact the secret and destination URL. The exported `Secret` and `URL` fields remain available for explicit handling and must not be logged separately. For incoming events, construct `webhooks.NewVerifier(secret)` from `api/webhooks` with the subscription secret. Pass the original headers and raw body to `Verify`, then persist the event ID to deduplicate deliveries. Bound the HTTP read before loading the body: `request.Body = http.MaxBytesReader(writer, request.Body, webhooks.DefaultWebhookBodyLimit)`. The default verifier limit is 1 MiB; use `NewVerifierWithBodyLimit` and the same ingress limit if your installation requires a larger compact v2 notification.
- `Platform()` exposes scopes, usage, health and the published contracts and schemas.

The webhook verifier also bounds unauthenticated headers before processing them: at most 256 fields and 256 total values, 64 KiB in aggregate, 256 bytes per name, 8 KiB per value, and 128 bytes for the event type. Configure a matching header limit at the HTTP ingress when accepting internet traffic.

An idempotency key on webhook creation or secret rotation recovers the original one-time receipt only while the server retains it. The default retention is 24 hours and installations may configure 1–720 hours. After that window, inspect the subscription before creating another or deliberately rotating its secret.

## Tests

```sh
go vet ./...
go test ./...
go test -race ./...
```

To verify real HTTP responses, set `IEX_SDK_TEST_ORIGIN`, `IEX_SDK_TEST_BEARER_TOKEN` and `IEX_SDK_TEST_HMAC_SECRET` through a local secret source for your test installation. The smoke test checks one anonymous and two signed pings.

```sh
go test -run '^TestLivePing$' -count=1 -v .
```

The test fixtures identify the pinned JPcoin OpenAPI revision in `testdata/contract/source.json`.
