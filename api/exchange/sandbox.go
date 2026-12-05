package exchange

import (
	"context"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// SimulationResult wraps the sandbox operation's result.
type SimulationResult struct {
	Simulation Simulation `json:"simulation"`
}

// Simulation records a preflight simulation and the event it published.
type Simulation struct {
	ID              string    `json:"id"`
	WillCreateOrder bool      `json:"will_create_order"`
	CreatedTaskID   *int64    `json:"created_task_id"`
	Preflight       Preflight `json:"preflight"`
	EventID         string    `json:"event_id"`
}

// Simulate runs the sandbox preflight and publishes its event without creating an order.
func (c *Client) Simulate(ctx context.Context, input OrderRequest, options ...api.RequestOptions) (api.Response[SimulationResult], error) {
	return httpclient.Do[SimulationResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: "/private/sandbox/exchange/orders/simulate", Signed: true, Body: input, Options: api.ResolveOptions(options...),
	})
}
