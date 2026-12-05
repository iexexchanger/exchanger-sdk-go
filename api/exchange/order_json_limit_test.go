package exchange_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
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

// TestOrderRequestJSONRejectsDynamicStructs verifies that caller-defined Go
// structs cannot hide field selection or secondary escaping inside a dynamic
// request field, even when their standard JSON encoding is small and valid.
func TestOrderRequestJSONRejectsDynamicStructs(t *testing.T) {
	type first struct {
		Value int
	}
	type second struct {
		Value int
	}
	type embeddedConflict struct {
		first
		second
	}
	type namedString string
	type anonymousScalar struct {
		namedString
	}
	directConflictType := reflect.StructOf([]reflect.StructField{
		{Name: "A", Type: reflect.TypeFor[int](), Tag: `json:"x"`},
		{Name: "B", Type: reflect.TypeFor[int](), Tag: `json:"x"`},
	})
	directConflict := reflect.New(directConflictType).Elem()
	directConflict.Field(0).SetInt(1)
	directConflict.Field(1).SetInt(2)
	tests := []struct {
		name  string
		value any
	}{
		{name: "empty struct array", value: []struct{}{{}}},
		{name: "direct name conflict", value: directConflict.Interface()},
		{name: "embedded name conflict", value: embeddedConflict{first{1}, second{2}}},
		{name: "anonymous scalar", value: anonymousScalar{}},
		{name: "quoted string tag", value: struct {
			Value string `json:"v,string"`
		}{Value: strings.Repeat("\\", 128)}},
		{name: "omitzero tag", value: struct {
			Value int `json:"value,omitzero"`
		}{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			body := exchange.OrderRequest{UserFields: map[string]any{"value": test.value}}
			encoded, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := body.JSONWithLimit(int64(len(encoded))); err == nil ||
				!strings.Contains(err.Error(), "unsupported JSON struct") {
				t.Fatalf("dynamic struct = %v, want unsupported-struct error", err)
			}
		})
	}
}
