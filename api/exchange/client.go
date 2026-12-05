// Package exchange provides the exchange catalog, quotes, order lifecycle and sandbox operations.
package exchange

import (
	"fmt"
	"io"
	"strconv"

	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

const exchangePath = "/private/exchange"
const ordersPath = exchangePath + "/orders"

// Client reads routes and quotes, uploads order field files and runs order simulations.
type Client struct {
	executor *httpclient.Executor
}

// Format keeps diagnostic formatting from traversing the executor and its
// credentials when callers use a verb unsupported by the client type.
func (Client) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "exchanger exchange client")
}

// New binds the exchange operations to the SDK executor. Applications obtain
// the service from exchanger.Client.Exchange.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// OrdersClient handles the complete lifecycle of orders owned by the API account.
type OrdersClient struct {
	executor *httpclient.Executor
}

// Format keeps diagnostic formatting from traversing the order executor and
// its credentials when callers use a verb unsupported by the client type.
func (OrdersClient) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "exchanger orders client")
}

// NewOrders binds the order operations to the SDK executor. Applications obtain
// the service from exchanger.Client.Orders.
func NewOrders(executor *httpclient.Executor) *OrdersClient {
	return &OrdersClient{executor: executor}
}

// numericSegment formats a resource ID as a decimal path segment.
func numericSegment(id int64) string {
	return strconv.FormatInt(id, 10)
}

// orderPath bounds and escapes an opaque order identifier before placing it
// in the API path. An oversized identifier fails before URL escaping.
func orderPath(base string, id string) (string, error) {
	escapedID, err := httpclient.EscapePathSegment(id)
	if err != nil {
		return "", err
	}
	return base + "/" + escapedID, nil
}
