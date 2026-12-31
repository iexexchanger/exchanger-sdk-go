package exchanger

// UploadIntent reserves an upload for a declared purpose and target.
//
// Check expiration and accepted file rules before committing bytes to its UUID.
// A pending intent with zero MaxBytes and no allowed extensions cannot
// currently accept a document.
type UploadIntent struct {
	confidential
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

// IntentResult returns a file reservation as it progresses from creation through
// commit.
//
// Recheck the status before reusing an intent following a timeout.
type IntentResult struct {
	UploadIntent UploadIntent `json:"upload_intent"`
}

// OrderFieldUpload receives a short-lived token for a file already uploaded to an
// exchange field.
//
// Include it in the matching field group before it expires.
type OrderFieldUpload struct {
	confidential
	Token     string `json:"token"`
	PublicID  string `json:"public_id"`
	Name      string `json:"name"`
	Extension string `json:"extension"`
	MIMEType  string `json:"mime_type"`
	SizeBytes int64  `json:"size_bytes"`
	ExpiresAt string `json:"expires_at"`
}

// FieldResult returns a staged route upload.
//
// Add the resulting token to the matching form field before the upload expires.
type FieldResult struct {
	confidential
	File OrderFieldUpload `json:"file"`
}

// UploadedFile reports the file stored against a completed intent.
//
// The metadata is absent while the intent is pending. Check the original
// filename, byte count and hexadecimal SHA-256 digest before submitting
// the document for verification.
type UploadedFile struct {
	Size         *int64  `json:"size"`
	OriginalName *string `json:"original_name"`
	MIME         *string `json:"mime"`
	Checksum     *string `json:"checksum"`
}
