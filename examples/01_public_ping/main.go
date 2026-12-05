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

// run calls the anonymous health endpoint and prints its typed result.
func run() error {
	client, err := exampleenv.Client(false)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response, err := client.Platform().Ping(ctx)
	if err != nil {
		return err
	}
	return exampleenv.Output(struct {
		Status    string    `json:"status"`
		SiteName  string    `json:"site_name"`
		Time      time.Time `json:"time"`
		RequestID string    `json:"request_id"`
	}{response.Result.Status, response.Result.SiteName, response.Result.Time, response.Metadata.RequestID})
}
