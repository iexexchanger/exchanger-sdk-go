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

// run verifies that the issued Bearer token and HMAC secret authorize a request.
func run() error {
	client, err := exampleenv.Client(true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response, err := client.Platform().PrivatePing(ctx)
	if err != nil {
		return err
	}
	return exampleenv.Output(struct {
		Status    string `json:"status"`
		SiteName  string `json:"site_name"`
		RequestID string `json:"request_id"`
	}{response.Result.Status, response.Result.SiteName, response.Metadata.RequestID})
}
