package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/exampleenv"
)

const maximumOrderBodyBytes = 1 << 20

// main reports an example failure without printing the prepared request body.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run sends a caller-prepared order with a durable idempotency key. The same
// file bytes and key must be reused if the request outcome is unknown.
func run() error {
	if err := exampleenv.WritesEnabled(); err != nil {
		return err
	}
	client, err := exampleenv.Client(true)
	if err != nil {
		return err
	}
	filename, err := exampleenv.Required("IEX_SDK_ORDER_BODY_FILE")
	if err != nil {
		return err
	}
	operationKey, err := exampleenv.Required("IEX_SDK_IDEMPOTENCY_KEY")
	if err != nil {
		return err
	}
	file, err := os.Open(filename)
	if err != nil {
		return fmt.Errorf("open prepared order body: %w", err)
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maximumOrderBodyBytes+1))
	if err != nil {
		return fmt.Errorf("read prepared order body: %w", err)
	}
	if len(body) > maximumOrderBodyBytes || !json.Valid(body) {
		return fmt.Errorf("prepared order body must be valid JSON within %d bytes", maximumOrderBodyBytes)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	response, err := client.Orders().CreateRaw(ctx, json.RawMessage(body), operationKey)
	if err != nil {
		return err
	}
	return exampleenv.Output(struct {
		PublicID    string `json:"public_id"`
		RequestID   string `json:"request_id"`
		WasReplayed bool   `json:"idempotency_replayed"`
	}{response.Result.Order.PublicID, response.Metadata.RequestID,
		response.Metadata.IdempotencyReplayed})
}
