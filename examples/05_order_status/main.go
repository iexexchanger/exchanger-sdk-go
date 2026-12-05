package main

import (
	"context"
	"log"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/exampleenv"
)

// main reports an example failure without printing configuration or credentials.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run retrieves one order and prints only its identifiers, state and amounts.
func run() error {
	client, err := exampleenv.Client(true)
	if err != nil {
		return err
	}
	orderID, err := exampleenv.Required("IEX_SDK_ORDER_ID")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response, err := client.Orders().Get(ctx, orderID)
	if err != nil {
		return err
	}
	return exampleenv.Output(struct {
		PublicID  string `json:"public_id"`
		State     string `json:"state"`
		Give      string `json:"give"`
		Receive   string `json:"receive"`
		RequestID string `json:"request_id"`
	}{response.Result.PublicID, response.Result.Status.Key, response.Result.Amounts.Give,
		response.Result.Amounts.Receive, response.Metadata.RequestID})
}
