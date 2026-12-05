// Package exchange provides the exchange catalog, quotes, order lifecycle and sandbox operations.
package exchange

import (
	"net/url"
	"strconv"

	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

const exchangePath = "/private/exchange"
const ordersPath = exchangePath + "/orders"

// Client reads routes and quotes, uploads order field files and runs order simulations.
type Client struct {
	executor *httpclient.Executor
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

// NewOrders binds the order operations to the SDK executor. Applications obtain
// the service from exchanger.Client.Orders.
func NewOrders(executor *httpclient.Executor) *OrdersClient {
	return &OrdersClient{executor: executor}
}

// numericSegment formats a resource ID as a decimal path segment.
func numericSegment(id int64) string {
	return strconv.FormatInt(id, 10)
}

// orderPath escapes an opaque order identifier before placing it in the API path.
func orderPath(base string, id string) string {
	return base + "/" + url.PathEscape(id)
}
