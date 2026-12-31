// Command 02_signed_ping checks the current API credentials.
package main

import (
	"context"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// main performs one authenticated check. The trace ID can help identify
// the successful request without printing the response or the credentials.
func main() {
	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		reply, err := client.System.Authenticate(ctx)
		if err != nil {
			return err
		}
		return demo.Print(map[string]string{
			"status":     reply.Data.Status,
			"request_id": reply.Meta.RequestID,
		})
	})
}
