package httpclient

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const signatureVersion = "v2"

// sign attaches Bearer credentials and a fresh HMAC v2 signature to the
// exact path, query, content digest and idempotency key sent on the request.
func sign(request *http.Request, token, secret string, digest [sha256.Size]byte) {
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := rand.Text()
	signature := signatureFor(
		request.Method,
		request.URL.EscapedPath(),
		request.URL.RawQuery,
		digest,
		timestamp,
		nonce,
		request.Header.Get(idempotencyHeader),
		secret,
	)

	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("X-Api-Signature-Version", signatureVersion)
	request.Header.Set("X-Api-Timestamp", timestamp)
	request.Header.Set("X-Api-Nonce", nonce)
	request.Header.Set("X-Api-Signature", signature)
}

// signatureFor computes the eight-line canonical HMAC v2 message.
// An empty idempotency key still contributes the final newline.
func signatureFor(method, path, query string, digest [sha256.Size]byte, timestamp, nonce, key, secret string) string {
	canonical := strings.Join([]string{
		signatureVersion,
		method,
		path,
		query,
		hex.EncodeToString(digest[:]),
		timestamp,
		nonce,
		key,
	}, "\n")

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
