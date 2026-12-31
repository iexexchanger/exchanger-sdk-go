// Command 04_quote previews a route using an exact decimal amount.
package main

import (
	"context"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// main leaves decimal values in their original textual representation.
// The server's snapshot is only needed when continuing with this quote.
func main() {
	input := exchanger.QuoteInput{
		RouteID: demo.RouteID(),
		Amount:  demo.Required("IEX_SDK_AMOUNT"),
	}
	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		preview, err := client.Exchange.Quote(ctx, input)
		if err != nil {
			return err
		}
		quote := preview.Data.Quote
		return demo.Print(struct {
			Give    string  `json:"give"`
			Receive string  `json:"receive"`
			Rate    *string `json:"rate,omitempty"`
		}{Give: quote.Amounts.Give, Receive: quote.Amounts.Receive, Rate: quote.Rate.Value})
	})
}
