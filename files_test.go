package exchanger_test

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestUploadIntentMetadata compares the committed document with the original
// upload and checks the same metadata when a worker reads the intent later.
func TestUploadIntentMetadata(t *testing.T) {
	const identifier = "e8388e65-7ad7-49e4-a867-af4fabfeab9e"
	upload := exchanger.Upload{Filename: "synthetic-card.jpg", ContentType: "image/jpeg", Data: []byte("abc")}
	digest := fmt.Sprintf("%x", sha256.Sum256(upload.Data))
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeResult(t, w, http.StatusOK, fmt.Sprintf(`{"upload_intent":{
            "id":16,"uuid":%q,"purpose":"card_verification","status":"committed",
            "allowed_extensions":["jpg"],"max_bytes":1048576,
            "file":{"original_name":"synthetic-card.jpg","mime":"image/jpeg","size":3,"checksum":%q}
        }}`, identifier, digest))
	})
	committed, err := client.Files.Commit(t.Context(), identifier, upload)
	if err != nil {
		t.Fatal(err)
	}
	status, err := client.Files.Status(t.Context(), identifier)
	if err != nil {
		t.Fatal(err)
	}
	for name, result := range map[string]*exchanger.Result[exchanger.IntentResult]{"commit": committed, "status": status} {
		file := result.Data.UploadIntent.File
		if file.OriginalName == nil || *file.OriginalName != upload.Filename || file.Size == nil || *file.Size != int64(len(upload.Data)) ||
			file.MIME == nil || *file.MIME != upload.ContentType || file.Checksum == nil || *file.Checksum != digest {
			t.Errorf("%s did not retain the uploaded file metadata", name)
		}
	}
}

// TestUnavailablePendingUpload keeps an existing reservation readable when
// the operator disables its purpose before the document has been uploaded.
func TestUnavailablePendingUpload(t *testing.T) {
	const identifier = "5afd7a93-1b68-4bb9-a1aa-eaf604d14cfa"
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeResult(t, w, http.StatusOK, fmt.Sprintf(`{"upload_intent":{
            "id":17,"uuid":%q,"purpose":"identity_verification","status":"pending",
            "allowed_extensions":[],"max_bytes":0,
            "file":{"original_name":null,"mime":null,"size":null,"checksum":null}
        }}`, identifier))
	})
	status, err := client.Files.Status(t.Context(), identifier)
	if err != nil {
		t.Fatal(err)
	}
	intent := status.Data.UploadIntent
	if intent.Status != "pending" || intent.MaxBytes != 0 || len(intent.AllowedExtensions) != 0 || intent.File != (exchanger.UploadedFile{}) {
		t.Fatal("pending intent unexpectedly reported an available format or document")
	}
}

// TestUploadIntentLookup accepts the original UUID regardless of case.
// An unfamiliar status and nullable file fields remain readable when the
// response identifies the right intent.
func TestUploadIntentLookup(t *testing.T) {
	const identifier = "e8388e65-7ad7-49e4-a867-af4fabfeab9e"
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeResult(t, w, http.StatusOK, fmt.Sprintf(`{"upload_intent":{
			"id":16,"uuid":%q,"purpose":"card_verification","status":"awaiting_scan",
			"allowed_extensions":["jpg"],"max_bytes":1048576,
			"file":{"original_name":null,"mime":null,"size":null,"checksum":null}
		}}`, identifier))
	})
	for _, reference := range []string{strings.ToUpper(identifier), identifier} {
		reply, err := client.Files.Status(t.Context(), reference)
		if err != nil {
			t.Fatal(err)
		}
		intent := reply.Data.UploadIntent
		if intent.UUID != identifier || intent.Status != "awaiting_scan" || intent.File != (exchanger.UploadedFile{}) {
			t.Fatal("status lookup changed the reservation or its unavailable metadata")
		}
	}
	reply, err := client.Files.Status(t.Context(), "e8388e65-7ad7-49e4-a867-af4fabfeab9f")
	var protocol *exchanger.ProtocolError
	if reply != nil || !errors.As(err, &protocol) || protocol.Meta.RequestID != "contract" {
		t.Fatal("status lookup accepted a different reservation or lost its trace")
	}
}

// TestUploadReferencesRequireUUID checks both operations before dispatch.
// A decimal database ID or a mistyped slot must never receive an upload.
func TestUploadReferencesRequireUUID(t *testing.T) {
	client := fixtureClient(t, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid upload reference reached the HTTP transport")
	})
	photo := exchanger.Upload{Filename: "card.jpg", Data: []byte("synthetic")}
	for _, reference := range []string{"16", "00016", "opaque", "e8388e65-7ad7-49e4-a867-af4fabfeab9z"} {
		_, status := client.Files.Status(t.Context(), reference)
		_, commit := client.Files.Commit(t.Context(), reference, photo)
		if !isInvalid(status) || !isInvalid(commit) {
			t.Fatal("a file operation accepted a reference other than a UUID")
		}
	}
}

// TestConsumedUploadCommit covers a file that the verification worker has
// already claimed by the time the server recovers a committed upload.
// The caller must see the consumed state to avoid submitting the document twice.
func TestConsumedUploadCommit(t *testing.T) {
	committed := string(resultFixtures(t)["Files.Commit"])
	consumed := strings.Replace(committed, `"committed"`, `"consumed"`, 1)
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeResult(t, w, http.StatusOK, consumed)
	})
	file := exchanger.Upload{Filename: "fixture.txt", ContentType: "text/plain", Data: []byte("synthetic upload")}
	reply, err := client.Files.Commit(t.Context(), "70df4c90-2e0c-4f51-bf22-675fb00c6210", file)
	if err != nil || reply == nil || reply.Data.UploadIntent.Status != "consumed" {
		t.Fatal("the recovered commit did not retain the consumed state")
	}
}

// TestNullableCommitMetadata keeps the server's absent size distinct from zero.
// A valid slot and a successful state are still required even when the stored
// document has no published metadata to compare with the original bytes.
func TestNullableCommitMetadata(t *testing.T) {
	const identifier = "e8388e65-7ad7-49e4-a867-af4fabfeab9e"
	client := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeResult(t, w, http.StatusOK, fmt.Sprintf(`{"upload_intent":{
			"id":16,"uuid":%q,"purpose":"card_verification","status":"committed",
			"allowed_extensions":["jpg"],"max_bytes":1048576,
			"file":{"name":"ignored.jpg","mime":null,"size":null,"checksum":null}
		}}`, identifier))
	})
	file := exchanger.Upload{Filename: "synthetic-card.jpg", ContentType: "image/jpeg", Data: []byte("abc")}
	reply, err := client.Files.Commit(t.Context(), strings.ToUpper(identifier), file)
	if err != nil || reply == nil || reply.Data.UploadIntent.File != (exchanger.UploadedFile{}) {
		t.Fatal("nullable metadata did not survive a successful commit")
	}
}
