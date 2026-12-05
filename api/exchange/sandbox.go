package exchange

import (
	"bytes"
	"context"
	"encoding/json"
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

// Simulate runs the sandbox preflight and publishes its event without creating
// an order. A malformed success result or any claimed task creation is a
// protocol error because simulation must never create a real order.
func (c *Client) Simulate(ctx context.Context, input OrderRequest, options ...api.RequestOptions) (api.Response[SimulationResult], error) {
	response, err := httpclient.Do[SimulationResult](ctx, c.executor, httpclient.Request{
		Method: http.MethodPost, Path: "/private/sandbox/exchange/orders/simulate", Signed: true, Body: input, Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	simulation := response.Result.Simulation
	if simulation.ID == "" || simulation.EventID == "" || !simulationHasNoTask(response.RawResult) ||
		simulation.Preflight.Quote.Route.ID <= 0 ||
		!validRouteSnapshot(simulation.Preflight.Snapshot, simulation.Preflight.Quote.Route.ID) {
		return api.Response[SimulationResult]{}, &api.ProtocolError{
			Reason: "invalid simulation result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// simulationHasNoTask requires the explicit false and null values promised by
// the sandbox contract; Go zero values alone cannot distinguish omitted fields.
func simulationHasNoTask(raw json.RawMessage) bool {
	var result struct {
		Simulation struct {
			WillCreateOrder *bool           `json:"will_create_order"`
			CreatedTaskID   json.RawMessage `json:"created_task_id"`
		} `json:"simulation"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return false
	}
	return result.Simulation.WillCreateOrder != nil && !*result.Simulation.WillCreateOrder &&
		bytes.Equal(bytes.TrimSpace(result.Simulation.CreatedTaskID), []byte("null"))
}
