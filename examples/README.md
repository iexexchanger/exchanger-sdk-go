# Running the Go examples

Use Go 1.26 or later from the module root. Choose a test installation and set
its origin without `/api/v3`. For an isolated HTTP server on a numeric loopback
address, also set `IEX_SDK_ALLOW_INSECURE_LOOPBACK=1`.

```sh
export IEX_SDK_ORIGIN=https://exchange.example
go run ./examples/01_public_ping
```

[01](01_public_ping/main.go) needs only the origin. [09](09_webhook_receiver/main.go)
uses a separate secret. For all other commands load `IEX_SDK_BEARER_TOKEN` and
`IEX_SDK_HMAC_SECRET` from your secret store. Each REST command has a shared
30-second deadline. [Check the required permissions](../docs/api.md) if a
signed ping succeeds but a specific request fails.

## Choose a route and inspect a draft

| Command | Result | Additional settings |
| --- | --- | --- |
| [02_signed_ping](02_signed_ping/main.go) | Authentication status and request ID | None |
| [03_catalog](03_catalog/main.go) | A page of payment systems and routes | None |
| [04_quote](04_quote/main.go) | Give amount, receive amount and rate | `IEX_SDK_ROUTE_ID`, `IEX_SDK_AMOUNT` |
| [05_order_status](05_order_status/main.go) | Current state and amounts | `IEX_SDK_ORDER_ID` |
| [06_partner_balance](06_partner_balance/main.go) | Available and held balance, payout count | Partner statistics scope |
| [07_preflight](07_preflight/main.go) | Eligibility, missing fields and validation codes | Quote settings and optional accounts |
| [10_order_pages](10_order_pages/main.go) | Page and order counts, continuation flag | None |
| [11_route_form](11_route_form/main.go) | Field options and conditional requirements | Route ID and optional `IEX_SDK_FORM_CHOICES` |

```sh
go run ./examples/02_signed_ping
go run ./examples/03_catalog
export IEX_SDK_ROUTE_ID=123
export IEX_SDK_AMOUNT=10.50
go run ./examples/04_quote
go run ./examples/07_preflight
```

Replace `123` with an enabled route ID. Keep the amount as a positive decimal
string. Example 07 fetches a fresh quote and passes its snapshot to
`Exchange.Preflight`. Set `IEX_SDK_INCOME_ACCOUNT` and `IEX_SDK_OUTCOME_ACCOUNT`
for a route that needs payment details. Check `allowed` even on HTTP
success. A draft may need further answers.

Example 11 calls `Catalog.Capabilities` with the selected route ID.
When building a form for a pair of currencies, you can also pass
`exchanger.Selector{From: "USD", To: "BTC"}` to the same method.

To test an option locally, replace `bank` and `007` with a key and a string
value published for your route. Keep answers separate for `fields_in`,
`fields_out`, `direction_fields` and `user_fields`. This command never submits them.

```sh
IEX_SDK_FORM_CHOICES='{"fields_in":{"bank":"007"}}' go run ./examples/11_route_form
```

## Send a prepared order

**Only [08_create_order](08_create_order/main.go) creates an order.** Complete
the draft in your application and preflight again after any changes. Once `Allowed`
is true, assign `draft.Snapshot = &review.Snapshot`, where `review`
is `reply.Data.Preflight`. Call `draft.JSON()` and handle its error. Store the
resulting bytes privately alongside a unique idempotency key before sending.

Set `IEX_SDK_ORDER_BODY_FILE` to the saved JSON file (up to 1 MiB) and
`IEX_SDK_IDEMPOTENCY_KEY` to its paired key. Confirm the target installation,
then allow writes for this command only.

```sh
IEX_SDK_ALLOW_WRITES=1 go run ./examples/08_create_order
```

After a timeout, the server may already have created the order. Check its
state if possible. For a retry, use the identical file and key.
`Exchange.SubmitJSON` signs each attempt separately.

## Continue an import

Example 10 uses `History.Pages` to fetch at most three pages of 25 orders.
Commit each page before saving `page.Meta.Pagination.NextCursor` privately.
If `HasMore` is true, continue with that cursor in `Window.Cursor`, preserving
the sort, page size and filters. Breaking the loop stops further requests.

## Receive a local delivery

Set `IEX_SDK_WEBHOOK_SECRET` to the subscription secret, then run the receiver.

```sh
go run ./examples/09_webhook_receiver
```

Send the original signed bytes to `POST /webhook` on `127.0.0.1:8081`.
`IEX_SDK_WEBHOOK_LISTEN` accepts another numeric loopback host and port.
The handler limits the body to 1 MiB and returns the verified event ID and type.
For production, use HTTPS and store each event ID under a unique constraint
in the transaction that applies the event or queues it for processing.
