package main

import (
	"context"
	"log"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/exampleenv"
)

// paymentSystemSummary keeps the catalog example output compact.
type paymentSystemSummary struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// routeSummary shows the route identity and its current availability.
type routeSummary struct {
	ID      int64   `json:"id"`
	Name    *string `json:"name"`
	Enabled bool    `json:"enabled"`
}

// main reports an example failure without printing configuration or credentials.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run reads one page of payment systems and routes using signed requests.
func run() error {
	client, err := exampleenv.Client(true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	query := api.Query{"per_page": 10}
	systems, err := client.Exchange().PaymentSystems(ctx, query)
	if err != nil {
		return err
	}
	routes, err := client.Exchange().Routes(ctx, query)
	if err != nil {
		return err
	}
	systemSummaries := make([]paymentSystemSummary, 0, len(systems.Result))
	for _, system := range systems.Result {
		systemSummaries = append(systemSummaries, paymentSystemSummary{ID: system.ID, Name: system.Name})
	}
	routeSummaries := make([]routeSummary, 0, len(routes.Result))
	for _, route := range routes.Result {
		routeSummaries = append(routeSummaries, routeSummary{
			ID: route.ID, Name: route.Name, Enabled: route.IsEnabled,
		})
	}
	return exampleenv.Output(struct {
		PaymentSystems []paymentSystemSummary `json:"payment_systems"`
		Routes         []routeSummary         `json:"routes"`
	}{systemSummaries, routeSummaries})
}
