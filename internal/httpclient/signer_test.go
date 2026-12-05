package httpclient

import (
	"crypto/sha256"
	"net/http"
	"testing"
)

// TestSignEmptyGET matches a synthetic vector from the iEXExchanger PHP signer.
func TestSignEmptyGET(t *testing.T) {
	got := signatureFor(http.MethodGet, "/api/v3/private/ping", "", sha256.Sum256(nil),
		"1796493600", "ping-fixture-v2", "", "sdk-unit-test-secret")
	const want = "sha256=cdeaea6c4ebb9997a8342b18e0c2ac1bfa7106b672a482b788d4b2cee14ab856"
	if got != want {
		t.Fatalf("signature = %q, want %q", got, want)
	}
}
