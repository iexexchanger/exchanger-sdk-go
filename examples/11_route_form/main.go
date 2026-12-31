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

// readChoices stops before contacting the catalog if a group or answer has
// the wrong type. Decode into pointers so JSON null cannot silently select
// an empty option, which may trigger a conditional requirement.
func readChoices() map[string]map[string]string {
	raw := os.Getenv("IEX_SDK_FORM_CHOICES")
	if raw == "" {
		return nil
	}
	var choices map[string]map[string]*string
	if err := json.Unmarshal([]byte(raw), &choices); err != nil || choices == nil {
		demo.Stop("Provide a JSON object of grouped string answers in IEX_SDK_FORM_CHOICES.")
	}

	answers := make(map[string]map[string]string, len(choices))
	for name, values := range choices {
		switch name {
		case "fields_in", "fields_out", "direction_fields", "user_fields":
			if values == nil {
				demo.Stop("Provide a JSON object for each group in IEX_SDK_FORM_CHOICES.")
			}
		default:
			demo.Stop("Check the group names in IEX_SDK_FORM_CHOICES.")
		}
		answers[name] = make(map[string]string, len(values))
		for key, value := range values {
			if value == nil {
				demo.Stop("Provide a string for each answer in IEX_SDK_FORM_CHOICES.")
			}
			answers[name][key] = *value
		}
	}
	return answers
}

// main evaluates conditions locally. Each group gets only its own answers,
// even if the same field name is also present in a different group.
func main() {
	routeID := demo.RouteID()
	answers := readChoices()

	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		report, err := client.Catalog.Capabilities(ctx, exchanger.Selector{RouteID: routeID})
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
