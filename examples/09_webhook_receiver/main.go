// Command 09_webhook_receiver verifies local webhook deliveries independently
// of any REST credentials or installation URL.
package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/netip"
	"os"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/webhook"
)

// main binds the demonstration server to numeric loopback only. A production
// endpoint needs trusted HTTPS ingress and durable event deduplication.
func main() {
	address := os.Getenv("IEX_SDK_WEBHOOK_LISTEN")
	if address == "" {
		address = "127.0.0.1:8081"
	}
	target, err := netip.ParseAddrPort(address)
	if err != nil || !target.Addr().IsLoopback() || target.Port() == 0 {
		log.Fatal("Use a numeric loopback host and port in IEX_SDK_WEBHOOK_LISTEN.")
	}
	verifier, err := webhook.New(os.Getenv("IEX_SDK_WEBHOOK_SECRET"))
	if err != nil {
		log.Fatal("Check IEX_SDK_WEBHOOK_SECRET.")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook", receiver(verifier))
	server := http.Server{
		Addr:              target.String(),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("Unable to serve the local webhook endpoint.")
	}
}

// receiver authenticates bounded raw bytes before inspecting the event.
// Only the event ID and type are echoed back on successful verification.
func receiver(verifier *webhook.Verifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, webhook.DefaultBodyLimit))
		if err != nil {
			var oversized *http.MaxBytesError
			if errors.As(err, &oversized) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}

		event, err := verifier.Verify(r.Header, body)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		summary := map[string]string{"id": event.ID, "type": event.Type}
		if err := json.NewEncoder(w).Encode(summary); err != nil {
			log.Print("Unable to send the webhook acknowledgement.")
		}
	}
}
