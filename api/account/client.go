// Package account exposes the current client profile and reviews.
package account

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// Client performs account operations using the current API integration.
type Client struct {
	executor *httpclient.Executor
}

// Format writes a constant diagnostic for verbs delegated by fmt, preventing
// traversal of the executor and disclosure of API credentials.
func (Client) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "exchanger account client")
}

// New connects account operations to the SDK's internal HTTP executor.
// Applications obtain the service from exchanger.Client.Account.
func New(executor *httpclient.Executor) *Client {
	return &Client{executor: executor}
}

// Profile returns the authenticated client, order counters, and token summary.
// The server only includes a balance when the token has the balance scope.
// An incomplete successful profile is reported as a protocol error.
func (c *Client) Profile(ctx context.Context, options ...api.RequestOptions) (api.Response[ProfileResult], error) {
	response, err := httpclient.Do[ProfileResult](ctx, c.executor, httpclient.Request{
		Method:  http.MethodGet,
		Path:    "/private/client",
		Signed:  true,
		Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}

	balance := response.Result.Balance
	if response.Result.ID <= 0 || (balance != nil && (balance.Available == "" || balance.Hold == "")) {
		return api.Response[ProfileResult]{}, &api.ProtocolError{
			Reason: "invalid client profile result", Metadata: response.Metadata,
		}
	}

	return response, nil
}

// Reviews lists published reviews. Query may carry page or cursor settings and
// filters. Order details are visible only to that order's owner.
func (c *Client) Reviews(ctx context.Context, query api.Query, options ...api.RequestOptions) (api.Response[[]Review], error) {
	response, err := httpclient.Do[[]Review](ctx, c.executor, httpclient.Request{
		Method:         http.MethodGet,
		Path:           "/private/reviews",
		Signed:         true,
		Query:          query,
		MaxResultItems: httpclient.MaxPageItems,
		Options:        api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	for _, review := range response.Result {
		if !validReviewIdentity(review) {
			return api.Response[[]Review]{}, &api.ProtocolError{
				Reason: "invalid reviews result", Metadata: response.Metadata,
			}
		}
	}
	return response, nil
}

// CreateReview submits a review for an order owned by the current client.
func (c *Client) CreateReview(ctx context.Context, input ReviewRequest, options ...api.RequestOptions) (api.Response[ReviewResult], error) {
	response, err := httpclient.Do[ReviewResult](ctx, c.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    "/private/reviews",
		Signed:  true,
		Body:    input,
		Options: api.ResolveOptions(options...),
	})
	if err != nil {
		return response, err
	}
	if !validReviewIdentity(response.Result.Review) {
		return api.Response[ReviewResult]{}, &api.ProtocolError{
			Reason: "invalid review result", Metadata: response.Metadata,
		}
	}
	return response, nil
}

// validReviewIdentity checks the stable review ID and status name supplied by
// the server. A moderation status may have numeric ID zero, and review content
// or order details may be null without invalidating the review.
func validReviewIdentity(review Review) bool {
	return review.ID > 0 && review.Status.Name != ""
}
