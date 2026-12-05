package platform

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// ContractVersion describes one published API contract and its related schemas.
type ContractVersion struct {
	Key         string   `json:"key"`
	Version     string   `json:"version"`
	Title       string   `json:"title"`
	Status      string   `json:"status"`
	Stability   string   `json:"stability"`
	Description string   `json:"description"`
	Headers     []string `json:"headers"`
	Schemas     []string `json:"schemas"`
}

// SchemaRegistryItem identifies a schema registered by the current installation.
type SchemaRegistryItem struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Version     string `json:"version"`
	Contract    string `json:"contract"`
	ContentType string `json:"content_type"`
	Endpoint    string `json:"endpoint"`
}

// ContractsResult contains the contracts exposed by the selected endpoint.
type ContractsResult struct {
	Contracts []ContractVersion `json:"contracts"`
}

// ContractResult contains the requested contract version.
type ContractResult struct {
	Contract ContractVersion `json:"contract"`
}

// SchemasResult contains the schema registry visible to the caller.
type SchemasResult struct {
	Schemas []SchemaRegistryItem `json:"schemas"`
}

// SchemaResult preserves a JSON Schema document including unknown keywords.
type SchemaResult struct {
	Schema json.RawMessage `json:"schema"`
}

// PublicContracts returns the published contracts without credentials.
func (c *Client) PublicContracts(ctx context.Context, options ...api.RequestOptions) (api.Response[ContractsResult], error) {
	return read[ContractsResult](ctx, c, "/public/contracts", false, options)
}

// PublicContract looks up one published contract by its registry key without credentials.
func (c *Client) PublicContract(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[ContractResult], error) {
	return read[ContractResult](ctx, c, "/public/contracts/"+url.PathEscape(key), false, options)
}

// PublicSchemas lists the published JSON Schema documents without credentials.
func (c *Client) PublicSchemas(ctx context.Context, options ...api.RequestOptions) (api.Response[SchemasResult], error) {
	return read[SchemasResult](ctx, c, "/public/schemas", false, options)
}

// PublicSchema retrieves one published JSON Schema document without credentials.
func (c *Client) PublicSchema(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[SchemaResult], error) {
	return read[SchemaResult](ctx, c, "/public/schemas/"+url.PathEscape(key), false, options)
}

// Contracts lists contracts through the signed platform endpoint.
func (c *Client) Contracts(ctx context.Context, options ...api.RequestOptions) (api.Response[ContractsResult], error) {
	return read[ContractsResult](ctx, c, "/private/contracts", true, options)
}

// Contract reads one contract by its registry key through the signed endpoint.
func (c *Client) Contract(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[ContractResult], error) {
	return read[ContractResult](ctx, c, "/private/contracts/"+url.PathEscape(key), true, options)
}

// Schemas lists JSON Schema documents through the signed platform endpoint.
func (c *Client) Schemas(ctx context.Context, options ...api.RequestOptions) (api.Response[SchemasResult], error) {
	return read[SchemasResult](ctx, c, "/private/schemas", true, options)
}

// Schema retrieves one JSON Schema document through the signed endpoint.
func (c *Client) Schema(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[SchemaResult], error) {
	return read[SchemaResult](ctx, c, "/private/schemas/"+url.PathEscape(key), true, options)
}
