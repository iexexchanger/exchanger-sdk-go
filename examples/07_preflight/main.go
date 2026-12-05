package main

import (
	"context"
	"log"
	"os"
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

// run obtains a fresh snapshot and asks the server which order fields are missing.
// Preflight evaluates the request without creating an order.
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
	pricing := exchange.QuoteRequest{RouteID: routeID, Amount: amount}
	quote, err := client.Exchange().Quote(ctx, pricing)
	if err != nil {
		return err
	}
	input := exchange.OrderRequest{
		QuoteRequest:  pricing,
		Snapshot:      quote.Result.Snapshot,
		FromRequisite: os.Getenv("IEX_SDK_FROM_REQUISITE"),
		ToRequisite:   os.Getenv("IEX_SDK_TO_REQUISITE"),
	}
	response, err := client.Orders().Preflight(ctx, input)
	if err != nil {
		return err
	}
	return exampleenv.Output(struct {
		Allowed       bool                       `json:"allowed"`
		CanCreate     bool                       `json:"can_create_order"`
		MissingFields []exchange.MissingField    `json:"missing_fields"`
		Issues        []exchange.ValidationIssue `json:"validation_issues"`
	}{response.Result.Preflight.Allowed, response.Result.Preflight.CanCreateOrder,
		response.Result.Preflight.MissingFields, response.Result.Preflight.ValidationIssues})
}
