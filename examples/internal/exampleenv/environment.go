// Package exampleenv contains shared input and output helpers for executable examples.
package exampleenv

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// Required returns a non-empty environment value without including its contents
// in an error. Keep credentials in the process environment or a secret manager.
func Required(name string) (string, error) {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return "", fmt.Errorf("%s must be set", name)
	}
	return value, nil
}

// Secret returns the exact non-empty environment bytes for a credential or
// webhook secret. Trimming would change the key used in an HMAC calculation.
func Secret(name string) (string, error) {
	value, exists := os.LookupEnv(name)
	if !exists || value == "" {
		return "", fmt.Errorf("%s must be set", name)
	}
	return value, nil
}

// PositiveID parses a required decimal resource ID from the environment.
func PositiveID(name string) (int64, error) {
	value, err := Required(name)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("%s must be a positive decimal ID", name)
	}
	return id, nil
}

// Client creates a public or signed SDK client for one installation. Local HTTP
// is accepted only when IEX_SDK_ALLOW_INSECURE_LOOPBACK is explicitly set to 1.
func Client(signed bool) (*exchanger.Client, error) {
	origin, err := Required("IEX_SDK_ORIGIN")
	if err != nil {
		return nil, err
	}
	config := exchanger.Config{
		Origin:                origin,
		AllowInsecureLoopback: os.Getenv("IEX_SDK_ALLOW_INSECURE_LOOPBACK") == "1",
	}
	if signed {
		config.BearerToken, err = Secret("IEX_SDK_BEARER_TOKEN")
		if err != nil {
			return nil, err
		}
		config.HMACSecret, err = Secret("IEX_SDK_HMAC_SECRET")
		if err != nil {
			return nil, err
		}
	}
	return exchanger.New(config)
}

// Output prints a deliberately selected result as indented JSON. Callers should
// avoid passing credentials, full request bodies, or sensitive order details.
func Output(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// WritesEnabled requires explicit acknowledgement before a state-changing API
// example sends its request. Read-only examples do not use this switch.
func WritesEnabled() error {
	if os.Getenv("IEX_SDK_ALLOW_WRITES") != "1" {
		return errors.New("set IEX_SDK_ALLOW_WRITES=1 to send a state-changing request")
	}
	return nil
}
