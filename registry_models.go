package exchanger

import (
	"encoding/json"
)

// ContractVersion identifies a published contract revision and the schemas and
// headers it depends on.
//
// Check its stability before adopting it in an integration.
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

// ContractList groups the API contracts exposed to this caller.
//
// The public and authenticated registries can expose different entries.
type ContractList struct {
	Contracts []ContractVersion `json:"contracts"`
}

// ContractRecord carries one contract revision retrieved by its stable key.
//
// Inspect the listed schemas before validating a payload locally.
type ContractRecord struct {
	Contract ContractVersion `json:"contract"`
}

// SchemaRegistryItem lists a schema revision, its parent contract and retrieval
// endpoint.
//
// Fetch the document by its key when your integration needs the field definitions.
type SchemaRegistryItem struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Version     string `json:"version"`
	Contract    string `json:"contract"`
	ContentType string `json:"content_type"`
	Endpoint    string `json:"endpoint"`
}

// SchemaList lists the schema documents described by a registry.
//
// Use the stable key from each entry to fetch its full definition.
type SchemaList struct {
	Schemas []SchemaRegistryItem `json:"schemas"`
}

// SchemaDocument stores the installation's published JSON Schema, including custom
// keywords.
//
// Use the original document to validate the corresponding payload revision.
type SchemaDocument struct {
	Schema json.RawMessage `json:"schema"`
}
