// Package demo handles environment settings and terminal output for the REST
// commands. It never prints API credentials or unfiltered errors.
package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// Signed creates one authenticated client for a command. The entire operation,
// including any additional pages, shares one deadline.
func Signed(command func(context.Context, *exchanger.Client) error) {
	config := Config()
	config.APIKey = Required("IEX_SDK_BEARER_TOKEN")
	config.Secret = Required("IEX_SDK_HMAC_SECRET")
	client, err := exchanger.New(config)
	if err != nil {
		Stop("Check the origin and credentials.")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	err = command(ctx, client)
	cancel()
	if err != nil {
		Stop("Command failed. Check configuration, scopes and input.")
	}
}

// Config reads the public connection settings. Only the signed commands
// attach credentials before constructing a client.
func Config() exchanger.Config {
	return exchanger.Config{
		BaseURL:               Required("IEX_SDK_ORIGIN"),
		AllowInsecureLoopback: os.Getenv("IEX_SDK_ALLOW_INSECURE_LOOPBACK") == "1",
	}
}

// Required stops on blank settings. Keep nonblank values byte-for-byte,
// including the decimal amount and any secret passed to the client.
func Required(name string) string {
	value := os.Getenv(name)
	if strings.TrimSpace(value) == "" {
		Stop("Set " + name + " before running this command.")
	}
	return value
}

// RouteID rejects non-canonical and overflowing decimal identifiers without
// performing a network request.
func RouteID() int64 {
	text := Required("IEX_SDK_ROUTE_ID")
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != text {
		Stop("IEX_SDK_ROUTE_ID must be a positive integer.")
	}
	return id
}

// Print writes the selected summary to stdout. Pass only the fields intended
// for display and return the encoding or output error to the command runner.
func Print[T any](summary T) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(summary)
}

// Stop terminates the example with a local diagnostic. Do not include any
// input values, remote messages or raw request data in the diagnostic.
func Stop(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}
