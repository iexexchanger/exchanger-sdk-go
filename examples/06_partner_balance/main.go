// Command 06_partner_balance reads the current partner's aggregate statistics.
package main

import (
	"context"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// main reads the balance and payout total from the same report. The token
// must have permission to view partner statistics.
func main() {
	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		report, err := client.Partners.Statistics(ctx)
		if err != nil {
			return err
		}
		return demo.Print(struct {
			Balance exchanger.PartnerBalance `json:"balance"`
			Payouts int64                    `json:"payouts"`
		}{
			Balance: report.Data.Balance,
			Payouts: report.Data.Statistics.Payouts.Total,
		})
	})
}
