package exchange_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/api/exchange"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// TestOrderRequestJSONWithLimit preserves recovery bytes at the exact limit
// while rejecting an insufficient budget before the caller persists them.
func TestOrderRequestJSONWithLimit(t *testing.T) {
	input := exchange.OrderRequest{
		QuoteRequest: exchange.QuoteRequest{
			RouteID: 7, Amount: "10.00",
			SelectedFees: &exchange.FeeSelection{Entries: []exchange.SelectedFee{{ID: 9}}},
		},
		UserFields: map[string]any{"note": "synthetic order"},
	}
	expected, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}

	defaultBody, err := input.JSON()
	if err != nil || !bytes.Equal(defaultBody, expected) {
		t.Fatalf("default order JSON = %q, error = %v, want %q", defaultBody, err, expected)
	}
	exactBody, err := input.JSONWithLimit(int64(len(expected)))
	if err != nil || !bytes.Equal(exactBody, expected) {
		t.Fatalf("exact-limit order JSON = %q, error = %v, want %q", exactBody, err, expected)
	}
	if _, err := input.JSONWithLimit(int64(len(expected) - 1)); err == nil {
		t.Fatal("accepted order JSON above the caller's byte limit")
	} else if _, ok := errors.AsType[*api.RequestError](err); !ok {
		t.Fatalf("error = %T, want RequestError", err)
	}
}

// TestOrderRequestJSONRejectsOversizedDynamicField covers the public pre-encode
// path, which runs before an HTTP request and does not use client configuration.
func TestOrderRequestJSONRejectsOversizedDynamicField(t *testing.T) {
	input := exchange.OrderRequest{
		QuoteRequest: exchange.QuoteRequest{RouteID: 7, Amount: "10.00"},
		UserFields: map[string]any{
			"note": strings.Repeat("x", int(httpclient.DefaultMaxRequestBytes)),
		},
	}
	if _, err := input.JSON(); err == nil {
		t.Fatal("accepted an oversized order request")
	} else if _, ok := errors.AsType[*api.RequestError](err); !ok {
		t.Fatalf("error = %T, want RequestError", err)
	}
}
