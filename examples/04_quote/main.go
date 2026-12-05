package main

import (
	"context"
	"log"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/exampleenv"
)

// main reports an example failure without printing configuration or credentials.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run quotes an exact decimal give amount on a published route.
func run() error {
	client, err := exampleenv.Client(true)
	if err != nil {
		return err
	}
	routeID, err := exampleenv.PositiveID("IEX_SDK_ROUTE_ID")
	if err != nil {
		return err
	}
	amount, err := exampleenv.Required("IEX_SDK_AMOUNT")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response, err := client.Exchange().Quote(ctx, exchange.QuoteRequest{RouteID: routeID, Amount: amount})
	if err != nil {
		return err
	}
	return exampleenv.Output(struct {
		RouteID   int64  `json:"route_id"`
		Give      string `json:"give"`
		Receive   string `json:"receive"`
		Rate      string `json:"rate"`
		RequestID string `json:"request_id"`
	}{response.Result.Quote.Route.ID, response.Result.Quote.Amounts.Give,
		response.Result.Quote.Amounts.Receive, response.Result.Quote.Rate.Value,
		response.Metadata.RequestID})
}
