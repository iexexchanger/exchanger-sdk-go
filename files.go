package exchanger

import (
	"context"
	"strconv"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
	"github.com/iexexchanger/exchanger-sdk-go/internal/operation"
)

// Files handles temporary verification uploads and exchange form files.
// Verification submissions use committed intent UUIDs. Exchange field answers
// carry expiring tokens scoped to one field.
//
// [Client.Files] uses the same authenticated integration for allocating upload
// slots and transferring bytes. The session enforces its upload budget before
// the transport sends a file.
type Files struct {
	nonBody
	session *session
}

// Begin allocates a one-time upload intent for an identity document or card
// photo.
//
// Supply the purpose and any resource or field binding required by the form.
// Read the returned UUID, allowed extensions, size limit and expiry before
// uploading. Reserving an intent transfers no file data. Pass
// Data.UploadIntent.UUID to [Files.Commit].
func (service *Files) Begin(
	ctx context.Context,
	input UploadInput,
	options ...Options,
) (*Result[IntentResult], error) {
	body, err := encodeInput(input, service.session.config.MaxRequestBytes)
	if err != nil {
		return nil, err
	}
	return perform[IntentResult](
		ctx,
		service.session,
		operation.FilesBegin,
		arguments{JSON: body},
		checkNewIntent(input.Purpose),
		options,
	)
}

// Status inspects a temporary upload by its intent UUID.
//
// Check the reported status, file metadata and commit or consumption timestamps
// before retrying a transfer. If the intent has expired or been consumed,
// request an appropriate new slot for new evidence. Use the UUID string from
// the original intent, without URL escaping it first.
func (service *Files) Status(ctx context.Context, intent string, options ...Options) (*Result[IntentResult], error) {
	if !jsoncheck.UUID(intent) {
		return nil, validationError("an upload intent UUID is required")
	}
	return perform[IntentResult](
		ctx,
		service.session,
		operation.FilesStatus,
		arguments{Path: map[string]string{"intent": intent}},
		checkIntentFor(intent),
		options,
	)
}

// Commit sends one file to a reserved upload intent and returns the updated
// intent.
//
// Use the UUID from allocation and respect the published file type, byte limit
// and expiry. The committed UUID can then be supplied with the appropriate
// verification. Inspect the intent after a timeout before attempting another
// upload. An expired slot or a file outside its allowed limits can prevent
// commitment. The reported size, if present, must match the uploaded bytes.
// A recovered commit can report a consumed intent if verification already
// claimed the file. Do not submit that identifier again.
func (service *Files) Commit(
	ctx context.Context,
	intent string,
	file Upload,
	options ...Options,
) (*Result[IntentResult], error) {
	if !jsoncheck.UUID(intent) {
		return nil, validationError("an upload intent UUID is required")
	}
	return perform[IntentResult](
		ctx,
		service.session,
		operation.FilesCommit,
		arguments{
			Path:   map[string]string{"intent": intent},
			Upload: &file,
		},
		checkCommitFor(intent, len(file.Data)),
		options,
	)
}

// AttachField uploads a file for one route, field group and numeric field ID.
//
// Use the upload coordinates published for the field. The response contains a
// one-time token tied to this integration and field. Supply it in the matching
// answers before expiry. For a user field, place tokens in a list under the
// published user field key. Use group "in", "out", "direction" or "user" and
// copy Data.File.Token into the order input.
func (service *Files) AttachField(
	ctx context.Context,
	routeID int64,
	group string,
	fieldID int64,
	file Upload,
	options ...Options,
) (*Result[FieldResult], error) {
	return perform[FieldResult](
		ctx,
		service.session,
		operation.FilesAttachField,
		arguments{
			Path: map[string]string{
				"route": strconv.FormatInt(routeID, 10),
				"group": group,
				"field": strconv.FormatInt(fieldID, 10),
			},
			Upload: &file,
		},
		checkFieldResult,
		options,
	)
}
