// Command 07_preflight checks a draft without submitting an order.
package main

import (
	"context"
	"os"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// issue identifies the failing input when present. The terminal summary
// omits server messages which could echo details from the draft.
type issue struct {
	Field *string `json:"field"`
	Code  string  `json:"code"`
}

// main prices the exact amount and attaches the returned snapshot to the
// same inputs. An incomplete draft can still receive a successful response.
func main() {
	pricing := exchanger.QuoteInput{
		RouteID: demo.RouteID(),
		Amount:  demo.Required("IEX_SDK_AMOUNT"),
	}
	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		quote, err := client.Exchange.Quote(ctx, pricing)
		if err != nil {
			return err
		}
		draft := exchanger.OrderInput{
			QuoteInput:     pricing,
			IncomeAccount:  os.Getenv("IEX_SDK_INCOME_ACCOUNT"),
			OutcomeAccount: os.Getenv("IEX_SDK_OUTCOME_ACCOUNT"),
			Snapshot:       &quote.Data.Snapshot,
		}
		reply, err := client.Exchange.Preflight(ctx, draft)
		if err != nil {
			return err
		}

		review := reply.Data.Preflight
		missing := make([]string, 0, len(review.MissingFields))
		for _, field := range review.MissingFields {
			missing = append(missing, field.Field)
		}
		issues := make([]issue, 0, len(review.ValidationIssues))
		for _, problem := range review.ValidationIssues {
			issues = append(issues, issue{Field: problem.Field, Code: problem.Code})
		}
		return demo.Print(struct {
			Allowed        bool     `json:"allowed"`
			CanCreateOrder bool     `json:"can_create_order"`
			Missing        []string `json:"missing_fields"`
			Issues         []issue  `json:"validation_issues"`
		}{
			Allowed:        review.Allowed,
			CanCreateOrder: review.CanCreateOrder,
			Missing:        missing,
			Issues:         issues,
		})
	})
}
