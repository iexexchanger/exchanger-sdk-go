// Command 03_catalog lists a small sample of payment systems and exchange routes.
package main

import (
	"context"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// routeChoice includes the route ID used for pricing. The service can
// publish a route without a display name.
type routeChoice struct {
	ID      int64   `json:"id"`
	Name    *string `json:"name"`
	Enabled bool    `json:"enabled"`
}

// main reads the first page of each collection and displays their identifiers.
// Use the enabled route IDs as IEX_SDK_ROUTE_ID in the quote command.
func main() {
	demo.Signed(func(ctx context.Context, client *exchanger.Client) error {
		window := exchanger.Window{PerPage: 10}
		systems, err := client.Catalog.PaymentSystems(ctx, exchanger.PaymentSystemQuery{Window: window})
		if err != nil {
			return err
		}
		routes, err := client.Catalog.Routes(ctx, exchanger.RouteQuery{Window: window})
		if err != nil {
			return err
		}

		names := make(map[int64]string, len(systems.Data))
		for _, system := range systems.Data {
			names[system.ID] = system.Name
		}
		choices := make([]routeChoice, 0, len(routes.Data))
		for _, route := range routes.Data {
			choices = append(choices, routeChoice{ID: route.ID, Name: route.Name, Enabled: route.IsEnabled})
		}
		return demo.Print(struct {
			Systems map[int64]string `json:"payment_systems"`
			Routes  []routeChoice    `json:"routes"`
		}{Systems: names, Routes: choices})
	})
}
