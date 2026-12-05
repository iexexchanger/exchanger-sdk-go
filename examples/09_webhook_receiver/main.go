package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/iexexchanger/exchanger-sdk-go/api/webhooks"
	"github.com/iexexchanger/exchanger-sdk-go/examples/internal/exampleenv"
)

// main reports server failures without disclosing the webhook secret or body.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run starts a local receiver that bounds the body before verifying its exact
// bytes. Production handlers must persist the event ID before processing it.
func run() error {
	secret, err := exampleenv.Secret("IEX_SDK_WEBHOOK_SECRET")
	if err != nil {
		return err
	}
	verifier, err := webhooks.NewVerifier(secret)
	if err != nil {
		return err
	}
	address := os.Getenv("IEX_SDK_WEBHOOK_LISTEN")
	if address == "" {
		address = "127.0.0.1:8081"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhook", func(writer http.ResponseWriter, request *http.Request) {
		request.Body = http.MaxBytesReader(writer, request.Body, webhooks.DefaultWebhookBodyLimit)
		body, readErr := io.ReadAll(request.Body)
		if readErr != nil {
			var maximumBytesError *http.MaxBytesError
			if errors.As(readErr, &maximumBytesError) {
				http.Error(writer, "webhook body is too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(writer, "invalid webhook", http.StatusBadRequest)
			return
		}
		notification, verifyErr := verifier.Verify(request.Header, body)
		if verifyErr != nil {
			http.Error(writer, "invalid webhook", http.StatusUnauthorized)
			return
		}
		// Persist notification.ID with a unique constraint before any business work.
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(struct {
			EventID string `json:"event_id"`
			Type    string `json:"type"`
		}{notification.ID, notification.Type})
	})
	server := &http.Server{
		Addr: address, Handler: mux,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	log.Printf("webhook receiver listening on %s", address)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
