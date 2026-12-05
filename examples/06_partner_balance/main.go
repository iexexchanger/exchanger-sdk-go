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

// run reads the partner's exact decimal balances and payout counts.
func run() error {
	client, err := exampleenv.Client(true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response, err := client.Partner().Statistics(ctx)
	if err != nil {
		return err
	}
	return exampleenv.Output(struct {
		Available string `json:"available"`
		Hold      string `json:"hold"`
		Currency  string `json:"currency"`
		Payouts   int64  `json:"payouts"`
	}{response.Result.Balance.Available, response.Result.Balance.Hold,
		response.Result.Balance.Currency, response.Result.Statistics.Payouts.Total})
}
