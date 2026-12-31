// Command 08_create_order submits one saved order using its durable operation key.
package main

import (
	"context"
	"errors"
	"io"
	"os"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// loadOrder reads a nonempty regular file of up to 1 MiB. Check the
// length again after reading so a growing file cannot produce a partial order.
func loadOrder(path string) ([]byte, error) {
	const limit = 1 << 20
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > limit {
		return nil, errors.New("expected a nonempty regular order file up to 1 MiB")
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) != info.Size() {
		return nil, errors.New("order file changed during the read")
	}
	return body, nil
}

// main requires explicit permission for this write. Recover an uncertain
// result with the same saved bytes and key, preserving every byte of JSON.
func main() {
	if os.Getenv("IEX_SDK_ALLOW_WRITES") != "1" {
		demo.Stop("Creating an order requires IEX_SDK_ALLOW_WRITES=1.")
	}
	key := demo.Required("IEX_SDK_IDEMPOTENCY_KEY")
	body, err := loadOrder(demo.Required("IEX_SDK_ORDER_BODY_FILE"))
	if err != nil {
		demo.Stop("Supply a readable, nonempty order file up to 1 MiB.")
	}

	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		reply, err := client.Exchange.SubmitJSON(ctx, body, key)
		if err != nil {
			return err
		}
		return demo.Print(struct {
			PublicID  string `json:"public_id"`
			Replayed  bool   `json:"replayed"`
			RequestID string `json:"request_id"`
		}{
			PublicID:  reply.Data.Order.PublicID,
			Replayed:  reply.Meta.IdempotencyReplayed,
			RequestID: reply.Meta.RequestID,
		})
	})
}
