package exchange_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
)

// TestSimulateRejectsIncompleteOrMutatingSuccess requires event and preflight
// identity without mistaking valid false flags or a nil task ID for an error.
func TestSimulateRejectsIncompleteOrMutatingSuccess(t *testing.T) {
	valid := `{"simulation":{"id":"11111111-1111-4111-8111-111111111111","will_create_order":false,"created_task_id":null,"preflight":{"allowed":false,"can_create_order":false,"quote":{"route":{"id":7}},"snapshot":` + validRouteSnapshot + `},"event_id":"22222222-2222-4222-8222-222222222222"}}`
	cases := []struct {
		name   string
		result string
		valid  bool
	}{
		{name: "valid declined simulation", result: valid, valid: true},
		{name: "empty result", result: `{}`},
		{name: "missing simulation ID", result: strings.Replace(valid, `"id":"11111111-1111-4111-8111-111111111111",`, ``, 1)},
		{name: "missing event ID", result: strings.Replace(valid, `,"event_id":"22222222-2222-4222-8222-222222222222"`, ``, 1)},
		{name: "missing creation flag", result: strings.Replace(valid, `"will_create_order":false,`, ``, 1)},
		{name: "missing task ID", result: strings.Replace(valid, `"created_task_id":null,`, ``, 1)},
		{name: "claims order creation", result: strings.Replace(valid, `"will_create_order":false`, `"will_create_order":true`, 1)},
		{name: "claims task ID", result: strings.Replace(valid, `"created_task_id":null`, `"created_task_id":0`, 1)},
		{name: "missing preflight route", result: strings.Replace(valid, `"route":{"id":7}`, `"route":{}`, 1)},
		{name: "empty preflight snapshot", result: strings.Replace(valid, validRouteSnapshot, `{}`, 1)},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			executor := testExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeResult(t, writer, http.StatusOK, test.result)
			})
			response, err := exchange.New(executor).Simulate(t.Context(), exchange.OrderRequest{})
			if test.valid {
				if err != nil || response.Result.Simulation.ID != "11111111-1111-4111-8111-111111111111" ||
					response.Result.Simulation.WillCreateOrder || response.Result.Simulation.CreatedTaskID != nil ||
					response.Result.Simulation.Preflight.Allowed {
					t.Fatalf("valid simulation = %#v, error = %v", response, err)
				}
				return
			}
			assertProtocolResult(t, err, "invalid simulation result", http.StatusOK)
		})
	}
}
