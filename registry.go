package exchanger

import (
	"context"

	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Registry discovers versioned API contracts and the JSON Schemas they
// reference. Choose the public or signed registry consistently when following
// keys between entries.
//
// [Client.Registry] binds public discovery and authenticated contract
// inspection to one installation. The selected operation determines whether the
// client signs the lookup.
type Registry struct {
	nonBody
	session *session
}

// PublicContracts lists the contract versions advertised to anonymous
// consumers.
//
// Inspect each key, version and stability label before choosing a contract. The
// response links to schema keys, so a discovery request can populate a selector
// without downloading the schema documents.
func (service *Registry) PublicContracts(ctx context.Context, options ...Options) (*Result[ContractList], error) {
	return perform[ContractList](
		ctx,
		service.session,
		operation.RegistryPublicContracts,
		arguments{},
		checkContractList,
		options,
	)
}

// PublicContract retrieves one published contract by its registry key without
// authentication.
//
// Use its version, declared headers and schema identifiers to prepare an
// integration. An unknown key fails the lookup. Refresh the public index before
// assuming the installation publishes that contract. Read Data.Contract.Schemas
// to discover the associated schema keys.
func (service *Registry) PublicContract(
	ctx context.Context,
	contract string,
	options ...Options,
) (*Result[ContractRecord], error) {
	return perform[ContractRecord](
		ctx,
		service.session,
		operation.RegistryPublicContract,
		arguments{
			Path: map[string]string{"contract": contract},
		},
		checkContractRecord,
		options,
	)
}

// PublicSchemas lists anonymously discoverable schema keys and their parent
// contracts.
//
// Use the returned content type and version to choose a document. The registry
// contains descriptions and references, so fetch the selected key separately
// when a validator needs the document itself.
func (service *Registry) PublicSchemas(ctx context.Context, options ...Options) (*Result[SchemaList], error) {
	return perform[SchemaList](
		ctx,
		service.session,
		operation.RegistryPublicSchemas,
		arguments{},
		checkSchemaList,
		options,
	)
}

// PublicSchema fetches the public JSON Schema for a selected schema key.
//
// Pass the key from the public index as a single path value. The result
// contains the schema document. The SDK leaves application payload validation
// against that document to the caller. Data.Schema holds the JSON document as a
// raw message.
func (service *Registry) PublicSchema(
	ctx context.Context,
	schema string,
	options ...Options,
) (*Result[SchemaDocument], error) {
	return perform[SchemaDocument](
		ctx,
		service.session,
		operation.RegistryPublicSchema,
		arguments{Path: map[string]string{"schema": schema}},
		checkSchemaDocument,
		options,
	)
}

// Contracts reads the contract index through the authenticated registry.
//
// Compare the reported version and stability of each contract with the
// integration's supported versions. A permissions failure belongs to this
// credential set and does not trigger an anonymous lookup. The token needs
// contract or scope catalog access to query this registry.
func (service *Registry) Contracts(ctx context.Context, options ...Options) (*Result[ContractList], error) {
	return perform[ContractList](
		ctx,
		service.session,
		operation.RegistryContracts,
		arguments{},
		checkContractList,
		options,
	)
}

// Contract loads the signed registry entry for a specific contract key.
//
// Use its required headers and schema references when checking an authenticated
// integration. If the key is no longer available, rediscover it in the signed
// contract list before changing request formats.
func (service *Registry) Contract(
	ctx context.Context,
	contract string,
	options ...Options,
) (*Result[ContractRecord], error) {
	return perform[ContractRecord](
		ctx,
		service.session,
		operation.RegistryContract,
		arguments{
			Path: map[string]string{"contract": contract},
		},
		checkContractRecord,
		options,
	)
}

// Schemas discovers the JSON Schemas visible through the authenticated
// registry.
//
// Match a document to its contract and version before fetching it. Cache the
// index by installation and access context to avoid mixing documents from
// different registries. Schema discovery requires schema, contract or scope
// catalog access.
func (service *Registry) Schemas(ctx context.Context, options ...Options) (*Result[SchemaList], error) {
	return perform[SchemaList](
		ctx,
		service.session,
		operation.RegistrySchemas,
		arguments{},
		checkSchemaList,
		options,
	)
}

// Schema downloads one schema document using the current account's credentials.
//
// Take the key from the signed schema index. A rejected lookup leaves no
// document to validate against. Retain the contract version alongside the
// document if it will be used offline. Decode Data.Schema only after the lookup
// succeeds.
func (service *Registry) Schema(
	ctx context.Context,
	schema string,
	options ...Options,
) (*Result[SchemaDocument], error) {
	return perform[SchemaDocument](
		ctx,
		service.session,
		operation.RegistrySchema,
		arguments{Path: map[string]string{"schema": schema}},
		checkSchemaDocument,
		options,
	)
}
