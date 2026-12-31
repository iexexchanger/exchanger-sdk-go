// Command 01_public_ping checks the installation without loading account credentials.
package main

import (
	"context"
	"time"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/demo"
)

// main reports the installation name and health status from the public API.
// Both the request and the response read are subject to a single deadline.
func main() {
	client, err := exchanger.New(demo.Config())
	if err != nil {
		demo.Stop("Check the installation origin.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	reply, err := client.System.Check(ctx)
	cancel()
	if err != nil {
		demo.Stop("The public ping failed.")
	}
	if err := demo.Print(map[string]string{"site": reply.Data.SiteName, "status": reply.Data.Status}); err != nil {
		demo.Stop("Unable to print the result.")
	}
}
