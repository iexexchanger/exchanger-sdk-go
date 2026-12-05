package httpclient

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestUploadLimitRejectsBeforeDispatch verifies that an oversized file is
// rejected before multipart buffering, hashing, or any network dispatch.
// The exact configured file-byte limit remains usable.
func TestUploadLimitRejectsBeforeDispatch(t *testing.T) {
	var calls atomic.Int32
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeResponse(t, writer, http.StatusCreated)
	})
	executor.config.MaxUploadBytes = 3

	operation := Request{
		Method: http.MethodPost, Path: "/private/exchange/orders/order-1/receipts", Signed: true,
		Options: api.RequestOptions{IdempotencyKey: "receipt-key-01"},
	}
	tooLarge := api.Upload{Filename: "receipt.pdf", ContentType: "application/pdf", Content: []byte("four")}
	operation.File = &tooLarge
	_, err := Do[json.RawMessage](t.Context(), executor, operation)
	if err == nil || !strings.Contains(err.Error(), "file size limit") || calls.Load() != 0 {
		t.Fatalf("oversized upload = %v, network calls = %d", err, calls.Load())
	}

	atLimit := api.Upload{Filename: "receipt.pdf", ContentType: "application/pdf", Content: []byte("123")}
	operation.File = &atLimit
	if _, err := Do[json.RawMessage](t.Context(), executor, operation); err != nil {
		t.Fatalf("upload at exact limit failed: %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("upload at exact limit made %d network calls, want one", calls.Load())
	}
}

// TestUploadMetadataLimit rejects a huge multipart header before its encoded
// representation can consume memory even when the file itself is tiny.
func TestUploadMetadataLimit(t *testing.T) {
	var calls atomic.Int32
	executor := requestExecutor(t, func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	})
	file := api.Upload{Filename: strings.Repeat("x", maxUploadMetadataBytes+1), Content: []byte("x")}
	_, err := Do[json.RawMessage](t.Context(), executor, Request{
		Method: http.MethodPost, Path: "/private/exchange/orders/order-1/receipts", Signed: true,
		File: &file, Options: api.RequestOptions{IdempotencyKey: "receipt-key-01"},
	})
	if err == nil || !strings.Contains(err.Error(), "metadata exceeds") || calls.Load() != 0 {
		t.Fatalf("oversized upload metadata = %v, network calls = %d", err, calls.Load())
	}
}

// TestDefaultUploadLimit keeps the file cap in place for direct executor users
// as well as callers of the root SDK Config constructor.
func TestDefaultUploadLimit(t *testing.T) {
	executor := New(Config{Timeout: time.Second})
	if executor.config.MaxUploadBytes != defaultMaxUploadBytes {
		t.Fatalf("default upload limit = %d, want %d", executor.config.MaxUploadBytes, defaultMaxUploadBytes)
	}
}
