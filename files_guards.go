package exchanger

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/iexexchanger/exchanger-sdk-go/internal/jsoncheck"
)

var (
	uploadChecksum = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	uploadIntent   = all(
		record(members{
			"id": positiveID, "purpose": nonempty, "status": nonempty,
			"uuid": func(value any) bool {
				id, ok := value.(string)
				return ok && jsoncheck.UUID(id)
			},
			"allowed_extensions": stringList, "max_bytes": uploadSize,
		}),
		optional("file", all(
			optional("size", nullable(uploadSize)),
			optional("checksum", nullable(func(value any) bool {
				checksum, ok := value.(string)
				return ok && uploadChecksum.MatchString(checksum)
			})),
		)),
		func(value any) bool {
			intent := value.(map[string]any)
			// A pending reservation can outlive its upload policy. In that case
			// the server reports no accepted extensions and no available bytes.
			return positiveID(intent["max_bytes"]) ||
				(intent["status"] == "pending" && len(intent["allowed_extensions"].([]any)) == 0)
		},
	)
)

// uploadSize checks byte counts without rounding large JSON integers. Zero is
// meaningful for an unavailable reservation, subject to its current policy.
func uploadSize(value any) bool {
	number, ok := value.(json.Number)
	if !ok {
		return false
	}
	size, err := number.Int64()
	return err == nil && size >= 0
}

// checkNewIntent requires a pending reservation for the same verification purpose
// the caller requested. An identity document and a card photo cannot share a slot.
func checkNewIntent(purpose string) guard {
	purpose = strings.TrimSpace(purpose)
	return record(members{"upload_intent": all(uploadIntent, func(value any) bool {
		intent := value.(map[string]any)
		return intent["purpose"] == purpose && intent["status"] == "pending"
	})})
}

// checkIntentFor matches the original UUID or decimal database ID, preserving
// leading-zero lookup support without changing the signed URL. Status reads
// can report new lifecycle states without losing the document metadata.
func checkIntentFor(reference string) guard {
	return record(members{"upload_intent": all(uploadIntent, func(value any) bool {
		intent := value.(map[string]any)
		if strings.Trim(reference, "0123456789") == "" {
			return intent["id"] == json.Number(strings.TrimLeft(reference, "0"))
		}
		return strings.EqualFold(intent["uuid"].(string), reference)
	})})
}

// checkCommitFor compares the reported size with the original file length,
// excluding multipart framing. Recovery may find a stored document already
// consumed by a verification worker. A pending reservation proves no upload.
func checkCommitFor(reference string, size int) guard {
	return all(checkIntentFor(reference), func(value any) bool {
		intent := value.(map[string]any)["upload_intent"].(map[string]any)
		if intent["status"] != "committed" && intent["status"] != "consumed" {
			return false
		}
		file, _ := intent["file"].(map[string]any)
		return file["size"] == nil || file["size"] == json.Number(strconv.Itoa(size))
	})
}
