package verification

import (
	"context"
	"net/http"

	"github.com/iexexchanger/exchanger-sdk-go/api"
	"github.com/iexexchanger/exchanger-sdk-go/internal/httpclient"
)

// UploadIntentRequest negotiates the permitted upload before a file is transferred.
// Purpose is identity_verification or card_verification. The server can reduce
// AllowedExtensions and MaxBytes to the active limits for that purpose.
type UploadIntentRequest struct {
	Purpose           string   `json:"purpose"`
	ResourceType      *string  `json:"resource_type,omitempty"`
	ResourceID        *string  `json:"resource_id,omitempty"`
	FieldKey          *string  `json:"field_key,omitempty"`
	AllowedExtensions []string `json:"allowed_extensions,omitempty"`
	MaxBytes          *int64   `json:"max_bytes,omitempty"`
}

// UploadedFile reports the metadata recorded for a committed file.
// Fields remain nil while the intent has no attached file.
type UploadedFile struct {
	Path         *string `json:"path"`
	OriginalName *string `json:"original_name"`
	MIME         *string `json:"mime"`
	Size         *int64  `json:"size"`
	Checksum     *string `json:"checksum"`
}

// UploadIntent identifies an upload and reports its current server limits and state.
type UploadIntent struct {
	ID                int64        `json:"id"`
	UUID              string       `json:"uuid"`
	Purpose           string       `json:"purpose"`
	ResourceType      *string      `json:"resource_type"`
	ResourceID        *string      `json:"resource_id"`
	FieldKey          *string      `json:"field_key"`
	Status            string       `json:"status"`
	AllowedExtensions []string     `json:"allowed_extensions"`
	MaxBytes          int64        `json:"max_bytes"`
	File              UploadedFile `json:"file"`
	ExpiresAt         *string      `json:"expires_at"`
	CommittedAt       *string      `json:"committed_at"`
	ConsumedAt        *string      `json:"consumed_at"`
}

// UploadIntentResult contains the created, retrieved, or committed intent.
type UploadIntentResult struct {
	UploadIntent UploadIntent `json:"upload_intent"`
}

// CreateUploadIntent opens an upload under the current client's verification policy.
func (c *Client) CreateUploadIntent(ctx context.Context, input UploadIntentRequest, options ...api.RequestOptions) (api.Response[UploadIntentResult], error) {
	response, err := submit[UploadIntentResult](ctx, c, "/private/files/upload-intents", input, options)
	return validateUploadIntentResult(response, err)
}

// UploadIntent reads an owned upload by its public UUID.
func (c *Client) UploadIntent(ctx context.Context, intent string, options ...api.RequestOptions) (api.Response[UploadIntentResult], error) {
	escapedIntent, err := httpclient.EscapePathSegment(intent)
	if err != nil {
		return api.Response[UploadIntentResult]{}, err
	}
	response, err := read[UploadIntentResult](ctx, c, "/private/files/upload-intents/"+escapedIntent, nil, options)
	return validateUploadIntentResult(response, err)
}

// CommitUploadIntent uploads one file into an existing pending intent. The
// transport signs the file bytes and sends them as the file multipart part.
func (c *Client) CommitUploadIntent(ctx context.Context, intent string, file api.Upload, options ...api.RequestOptions) (api.Response[UploadIntentResult], error) {
	escapedIntent, err := httpclient.EscapePathSegment(intent)
	if err != nil {
		return api.Response[UploadIntentResult]{}, err
	}
	response, err := httpclient.Do[UploadIntentResult](ctx, c.executor, httpclient.Request{
		Method:  http.MethodPost,
		Path:    "/private/files/upload-intents/" + escapedIntent + "/commit",
		Signed:  true,
		File:    &file,
		Options: api.ResolveOptions(options...),
	})
	return validateUploadIntentResult(response, err)
}
