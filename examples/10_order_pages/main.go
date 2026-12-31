// Command 10_order_pages counts orders in a bounded cursor traversal.
package main

import (
	"context"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// main requests at most three pages. A real importer must commit each
// page before persisting the cursor for the next one.
func main() {
	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		query := exchanger.OrderQuery{
			Window: exchanger.Window{Mode: "cursor", PerPage: 25},
			Sort:   "-id",
		}
		var summary struct {
			Pages  int  `json:"pages"`
			Orders int  `json:"orders"`
			More   bool `json:"has_more"`
		}
		for page, err := range client.History.Pages(ctx, query, 3) {
			if err != nil {
				return err
			}
			summary.Pages++
			summary.Orders += len(page.Data)
			pagination := page.Meta.Pagination
			summary.More = pagination != nil && pagination.HasMore
		}
		return demo.Print(summary)
	})
}
