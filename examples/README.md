# Executable examples

Each directory is a small, independent program for one API task. Run the
programs from this repository's root with Go 1.26 or later. They read settings
from environment variables and print selected result fields, never credentials.

```sh
export IEX_SDK_ORIGIN=https://exchange.example
go run ./examples/01_public_ping
```

For signed examples, also supply `IEX_SDK_BEARER_TOKEN` and
`IEX_SDK_HMAC_SECRET` through your local secret source. The origin is the
installation origin; the SDK adds `/api/v3` to API paths. For a local HTTP
sandbox only, set `IEX_SDK_ALLOW_INSECURE_LOOPBACK=1`.

| Program | Task | Additional input |
| --- | --- | --- |
| `01_public_ping` | Check API availability without credentials | None |
| `02_signed_ping` | Check Bearer and HMAC v2 credentials | Signed credentials |
| `03_catalog` | Read one page of payment systems and routes | Signed credentials |
| `04_quote` | Quote an exact give amount | `IEX_SDK_ROUTE_ID`, `IEX_SDK_AMOUNT` |
| `05_order_status` | Read an order's state and exact amounts | `IEX_SDK_ORDER_ID` |
| `06_partner_balance` | Read partner balance and payout count | Partner scope |
| `07_preflight` | Inspect route requirements without creating an order | Route ID, amount; optional requisites |
| `08_create_order` | Send a prepared order with a durable idempotency key | Prepared JSON file and explicit write switch |
| `09_webhook_receiver` | Verify incoming v2 notifications in a bounded HTTP handler | Separate webhook secret |

For example, inspect a quote and then preflight the same route:

```sh
export IEX_SDK_ROUTE_ID=123
export IEX_SDK_AMOUNT=10.50
go run ./examples/04_quote
go run ./examples/07_preflight
```

`IEX_SDK_AMOUNT` must be a decimal string. `07_preflight` can also read
`IEX_SDK_FROM_REQUISITE` and `IEX_SDK_TO_REQUISITE`. Route contracts may require
other fields. Inspect the returned missing fields and the route's published
capabilities before adapting an order form. A route snapshot expires; obtain a
fresh quote before preflight or creation.

## Creating an order

`08_create_order` deliberately accepts an already prepared JSON body. In your
application, build an `exchange.OrderRequest`, call `Orders().Preflight`, then
call `OrderRequest.JSON()` and save those exact bytes with a new idempotency key
before the first create attempt. Set `IEX_SDK_ORDER_BODY_FILE` to that saved
file and `IEX_SDK_IDEMPOTENCY_KEY` to the paired key. Sending requires an
explicit switch:

```sh
IEX_SDK_ALLOW_WRITES=1 go run ./examples/08_create_order
```

The example reads at most 1 MiB from the prepared file. If a transport failure
leaves the outcome unknown, look up the order or retry with the same file bytes
and key. Do not generate a new key for a retry. Keep prepared request files
private because they can contain customer requisites.

## Receiving webhooks

Set `IEX_SDK_WEBHOOK_SECRET` to the separate subscription secret and run:

```sh
go run ./examples/09_webhook_receiver
```

The handler listens on `127.0.0.1:8081` by default; override it with
`IEX_SDK_WEBHOOK_LISTEN`. It accepts `POST /webhook`, limits the raw body to
1 MiB before reading, and verifies the exact bytes and signed headers. It only
returns the verified event ID and type. A production consumer must persist the
event ID with a unique constraint before performing business work, so repeated
deliveries cannot apply an operation twice. Keep the endpoint behind HTTPS in
production.
