// Command 05_order_status reads the current state of one exchange order.
package main

import (
	"context"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// main keeps the order reference as text. Only the state and amounts are
// printed alongside the public ID, leaving payment instructions private.
func main() {
	reference := demo.Required("IEX_SDK_ORDER_ID")
	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		reply, err := client.Orders.Find(ctx, reference)
		if err != nil {
			return err
		}
		order := reply.Data
		return demo.Print(map[string]string{
			"public_id": order.PublicID,
			"state":     order.Status.Key,
			"give":      order.Amounts.Give,
			"receive":   order.Amounts.Receive,
		})
	})
}
