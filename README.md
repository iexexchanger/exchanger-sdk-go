# iEXExchanger for Go

Build a checkout or a partner integration with Public API v3. The Go client covers route discovery, quotes, orders, payments and reporting. The `webhook` package verifies incoming v2 events independently of the HTTP client.

[API reference](docs/api.md) · [Integration guide](docs/workflows.md) · [Examples](examples/README.md)

## Install

This checkout targets **OpenAPI 5.0.0** at `/api/v3`. To try the changes before release, run the [examples from this checkout](examples/README.md) against a server with the same contract. The installation command below selects the published release. Check the [changelog](CHANGELOG.md) for differences.

The module uses the standard library and requires Go 1.26 or later.

```sh
go get github.com/iexexchanger/exchanger-sdk-go
```

## Check your connection

Set `IEX_SDK_ORIGIN` to the installation origin, such as `https://exchange.example`. The client supplies the API path. Read the token and its signing secret from the server environment.

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "time"

    "github.com/iexexchanger/exchanger-sdk-go"
)

func main() {
    client, err := exchanger.New(exchanger.Config{
        BaseURL: os.Getenv("IEX_SDK_ORIGIN"),
        APIKey:  os.Getenv("IEX_SDK_BEARER_TOKEN"),
        Secret:  os.Getenv("IEX_SDK_HMAC_SECRET"),
    })
    if err != nil {
        log.Fatal(err)
    }

    ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
    defer cancel()

    ping, err := client.System.Authenticate(ctx)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(ping.Data.SiteName, ping.Data.Status, ping.Meta.RequestID)
}
```

Reuse the configured client across goroutines. Give each workflow its own context. For a public availability check, omit both credentials and call `client.System.Check(ctx)`.

## Quote an exchange

Use `client.Catalog.Routes` to find a route ID. Pass `exchanger.Selector{RouteID: routeID}` or a currency pair such as `exchanger.Selector{From: "USD", To: "BTC"}` to `client.Catalog.Resolve(ctx, selection)`. The returned operation contract contains the form rules in `Data.Contract.DynamicFields` and the rate options in `Data.Route.Rate`.

When `Rate.Selectable` is true, check each entry in `Rate.Modes` for its optional fee and `IsDisplayed` flag. Set `QuoteInput.TypeRate` to `"fixed"` or `"floating"` for an explicit choice. Leave it empty to use `Rate.Default`. Keep the choice unchanged through preflight and submission.

Pass the amount as a decimal string. This function checks the order without submitting it.

```go
func checkOrder(ctx context.Context, client *exchanger.Client, routeID int64) (bool, error) {
    pricing := exchanger.QuoteInput{RouteID: routeID, Amount: "10.50"}
    offer, err := client.Exchange.Quote(ctx, pricing)
    if err != nil {
        return false, err
    }
    fmt.Println("Customer receives", offer.Data.Quote.Amounts.Receive)

    order := exchanger.OrderInput{
        QuoteInput: pricing,
        Snapshot:   &offer.Data.Snapshot,
    }
    review, err := client.Exchange.Preflight(ctx, order)
    if err != nil {
        return false, err
    }
    return review.Data.Preflight.Allowed, nil
}
```

If the form is incomplete, inspect `MissingFields` and `ValidationIssues` on the preflight result. Pass the same selector to `client.Catalog.Capabilities(ctx, selection)` to discover field rules and upload requirements. Repeat preflight after changing the input.

## Submit and track an order

After the customer approves the terms, store the bytes returned by `order.JSON()` together with a unique operation key. Handle the serialization error before saving the pair. A worker can send the stored request and persist the returned public ID before scheduling a status check.

```go
func submitApprovedOrder(ctx context.Context, client *exchanger.Client, body []byte, key string) (string, error) {
    reply, err := client.Exchange.SubmitJSON(ctx, body, key)
    if err != nil {
        return "", err
    }
    return reply.Data.Order.PublicID, nil
}

func readOrderState(ctx context.Context, client *exchanger.Client, publicID string) (string, error) {
    reply, err := client.Orders.Summary(ctx, publicID)
    if err != nil {
        return "", err
    }
    return reply.Data.Status.Key, nil
}
```

If submission times out, [retry with the same bytes and key](docs/workflows.md#recover-a-write-after-a-timeout). Once you have the public ID, use it for subsequent reads. See the runnable examples for [submission](examples/08_create_order/main.go) and [tracking](examples/05_order_status/main.go).

## Read order history

```go
func listOrders(ctx context.Context, client *exchanger.Client) error {
    query := exchanger.OrderQuery{
        Window: exchanger.Window{Mode: "cursor", PerPage: 25},
    }
    for page, err := range client.History.Pages(ctx, query, 4) {
        if err != nil {
            return err
        }
        for _, order := range page.Data {
            fmt.Println(order.PublicID)
        }
    }
    return nil
}
```

The iterator fetches at most four pages. A `break` stops the next request. Use `client.History.List(ctx, query)` for one page.

## Handle failures

Use `errors.As` to distinguish the error categories.

| Error | What to do |
| --- | --- |
| `*exchanger.ValidationError` | Correct the local request. |
| `*exchanger.APIError` | Branch on `Code`. Use `Meta.RequestID` for support. |
| `*exchanger.TransportError` | Check connectivity and the caller’s context. |
| `*exchanger.ProtocolError` | Investigate the unexpected response before resuming. |

Even after a cancellation or timeout, the server may have committed a write. See [recovery and webhook processing](docs/workflows.md) for how to continue safely.

## License

This SDK is available under the [MIT License](LICENSE).
