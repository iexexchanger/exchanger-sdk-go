// Command 11_route_form previews conditional fields for each group of a route.
package main

import (
	"context"
	"encoding/json"
	"os"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// prompt shows the current requirement and available options. Preserve option
// values as strings so distinct selections such as "7" and "007" stay distinct.
type prompt struct {
	Key      string                  `json:"key"`
	Required bool                    `json:"required"`
	Options  []exchanger.FieldOption `json:"options"`
}

// main evaluates conditions locally. Each group gets only its own answers,
// even if the same field name is also present in a different group.
func main() {
	routeID := demo.RouteID()
	answers := make(map[string]map[string]string)
	if raw := os.Getenv("IEX_SDK_FORM_CHOICES"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &answers); err != nil || answers == nil {
			demo.Stop("Provide a JSON object of grouped string answers in IEX_SDK_FORM_CHOICES.")
		}
		for name, values := range answers {
			if values == nil || (name != "fields_in" && name != "fields_out" && name != "direction_fields" && name != "user_fields") {
				demo.Stop("Check the group names and answer objects in IEX_SDK_FORM_CHOICES.")
			}
		}
	}

	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		report, err := client.Catalog.Capabilities(ctx, routeID)
		if err != nil {
			return err
		}
		form := report.Data.Capabilities.DynamicFields
		groups := map[string][]exchanger.ExchangeDynamicField{
			"fields_in":        form.FieldsIn,
			"fields_out":       form.FieldsOut,
			"direction_fields": form.DirectionFields,
			"user_fields":      form.UserFields,
		}
		result := make(map[string][]prompt)
		for name, fields := range groups {
			prompts := make([]prompt, 0, len(fields))
			for _, field := range fields {
				prompts = append(prompts, prompt{
					Key:      field.Key,
					Required: field.IsRequired(answers[name]),
					Options:  field.Options,
				})
			}
			result[name] = prompts
		}
		return demo.Print(result)
	})
}
