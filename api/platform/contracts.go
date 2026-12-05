package platform

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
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
	response, err := read[ContractsResult](ctx, c, "/public/contracts", false, options)
	return validatePlatformResult(response, err, validContracts(response.Result), "invalid contracts result")
}

// PublicContract looks up one published contract by its registry key without credentials.
func (c *Client) PublicContract(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[ContractResult], error) {
	escapedKey, err := httpclient.EscapePathSegment(key)
	if err != nil {
		return api.Response[ContractResult]{}, err
	}
	response, err := read[ContractResult](ctx, c, "/public/contracts/"+escapedKey, false, options)
	return validatePlatformResult(response, err, validContract(response.Result.Contract), "invalid contract result")
}

// PublicSchemas lists the published JSON Schema documents without credentials.
func (c *Client) PublicSchemas(ctx context.Context, options ...api.RequestOptions) (api.Response[SchemasResult], error) {
	response, err := read[SchemasResult](ctx, c, "/public/schemas", false, options)
	return validatePlatformResult(response, err, validSchemas(response.Result), "invalid schemas result")
}

// PublicSchema retrieves one published JSON Schema document without credentials.
func (c *Client) PublicSchema(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[SchemaResult], error) {
	escapedKey, err := httpclient.EscapePathSegment(key)
	if err != nil {
		return api.Response[SchemaResult]{}, err
	}
	response, err := read[SchemaResult](ctx, c, "/public/schemas/"+escapedKey, false, options)
	return validatePlatformResult(response, err, isJSONObject(response.Result.Schema), "invalid schema result")
}

// Contracts lists contracts through the signed platform endpoint.
func (c *Client) Contracts(ctx context.Context, options ...api.RequestOptions) (api.Response[ContractsResult], error) {
	response, err := read[ContractsResult](ctx, c, "/private/contracts", true, options)
	return validatePlatformResult(response, err, validContracts(response.Result), "invalid contracts result")
}

// Contract reads one contract by its registry key through the signed endpoint.
func (c *Client) Contract(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[ContractResult], error) {
	escapedKey, err := httpclient.EscapePathSegment(key)
	if err != nil {
		return api.Response[ContractResult]{}, err
	}
	response, err := read[ContractResult](ctx, c, "/private/contracts/"+escapedKey, true, options)
	return validatePlatformResult(response, err, validContract(response.Result.Contract), "invalid contract result")
}

// Schemas lists JSON Schema documents through the signed platform endpoint.
func (c *Client) Schemas(ctx context.Context, options ...api.RequestOptions) (api.Response[SchemasResult], error) {
	response, err := read[SchemasResult](ctx, c, "/private/schemas", true, options)
	return validatePlatformResult(response, err, validSchemas(response.Result), "invalid schemas result")
}

// Schema retrieves one JSON Schema document through the signed endpoint.
func (c *Client) Schema(ctx context.Context, key string, options ...api.RequestOptions) (api.Response[SchemaResult], error) {
	escapedKey, err := httpclient.EscapePathSegment(key)
	if err != nil {
		return api.Response[SchemaResult]{}, err
	}
	response, err := read[SchemaResult](ctx, c, "/private/schemas/"+escapedKey, true, options)
	return validatePlatformResult(response, err, isJSONObject(response.Result.Schema), "invalid schema result")
}

// validContracts accepts an empty registry but rejects malformed published entries.
func validContracts(result ContractsResult) bool {
	if result.Contracts == nil {
		return false
	}
	for _, contract := range result.Contracts {
		if !validContract(contract) {
			return false
		}
	}
	return true
}

// validContract checks the stable identity and metadata emitted by the registry.
// Header and schema lists can be empty, but the registry always includes them.
func validContract(contract ContractVersion) bool {
	return contract.Key != "" && contract.Version != "" && contract.Title != "" &&
		contract.Status != "" && contract.Stability != "" && contract.Description != "" &&
		contract.Headers != nil && contract.Schemas != nil
}

// validSchemas accepts an empty catalog but requires complete registry entries.
func validSchemas(result SchemasResult) bool {
	if result.Schemas == nil {
		return false
	}
	for _, schema := range result.Schemas {
		if schema.Key == "" || schema.Title == "" || schema.Version == "" ||
			schema.Contract == "" || schema.ContentType == "" || schema.Endpoint == "" {
			return false
		}
	}
	return true
}

// isJSONObject accepts any JSON Schema object, including an empty document.
// Unknown schema keywords remain available in the original raw bytes.
func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed)
}

// validatePlatformResult gives malformed successful results a protocol error
// while preserving the HTTP metadata needed to diagnose the upstream response.
func validatePlatformResult[T any](response api.Response[T], err error, valid bool, reason string) (api.Response[T], error) {
	if err != nil {
		return response, err
	}
	if !valid {
		return api.Response[T]{}, &api.ProtocolError{Reason: reason, Metadata: response.Metadata}
	}
	return response, nil
}
