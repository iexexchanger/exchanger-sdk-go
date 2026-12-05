package httpclient

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/iexexchanger/exchanger-sdk-go/api"
)

// TestValidLocale checks the bounded ASCII grammar shared by configuration
// and per-request locale overrides without accepting separators or controls.
func TestValidLocale(t *testing.T) {
	for _, locale := range []string{
		"", "en", "ru-RU", "zh_Hans_CN", strings.Repeat("a", maxLocaleBytes),
	} {
		if !ValidLocale(locale) {
			t.Errorf("rejected valid locale %q", locale)
		}
	}
	for _, locale := range []string{
		strings.Repeat("a", maxLocaleBytes+1), "_en", "en_", "en--US", "en US", "en\nUS", "fr.31", "日本語",
	} {
		if ValidLocale(locale) {
			t.Errorf("accepted invalid locale %q", locale)
		}
	}
}

// TestInvalidRequestHeadersPrecedePayloadWork ensures invalid optional headers
// fail before malformed JSON or upload metadata is inspected and before HTTP.
func TestInvalidRequestHeadersPrecedePayloadWork(t *testing.T) {
	var calls atomic.Int32
	executor := requestExecutor(t, func(writer http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeResponse(t, writer, http.StatusOK)
	})
	for _, testcase := range []struct {
		name    string
		options api.RequestOptions
		body    any
		file    *api.Upload
	}{
		{
			name:    "oversized locale before JSON",
			options: api.RequestOptions{Locale: strings.Repeat("a", maxLocaleBytes+1)},
			body:    json.RawMessage(`{`),
		},
		{
			name:    "invalid locale before upload",
			options: api.RequestOptions{Locale: "en--US"},
			file:    &api.Upload{Filename: "../invalid", Content: []byte("synthetic")},
		},
		{
			name:    "invalid correlation before JSON",
			options: api.RequestOptions{CorrelationID: "invalid\nheader"},
			body:    json.RawMessage(`{`),
		},
		{
			name:    "oversized correlation before JSON",
			options: api.RequestOptions{CorrelationID: strings.Repeat("a", maxCorrelationBytes+1)},
			body:    json.RawMessage(`{`),
		},
	} {
		t.Run(testcase.name, func(t *testing.T) {
			_, err := Do[json.RawMessage](t.Context(), executor, Request{
				Method: http.MethodPost, Path: "/private/sandbox/exchange/orders/simulate",
				Signed: true, Body: testcase.body, File: testcase.file, Options: testcase.options,
			})
			requestError, ok := errors.AsType[*api.RequestError](err)
			if !ok || requestError.Reason != "locale or correlation identifier contains invalid characters" {
				t.Fatalf("error = %#v, want early optional-header validation", err)
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatalf("invalid request headers reached HTTP %d times", calls.Load())
	}
}

// TestRequestLocaleSelection verifies that a validated per-call locale
// overrides the configured fallback in the actual outbound HTTP header.
func TestRequestLocaleSelection(t *testing.T) {
	sentLocales := make(chan string, 2)
	executor := requestExecutor(t, func(writer http.ResponseWriter, request *http.Request) {
		sentLocales <- request.Header.Get("X-Locale")
		writeResponse(t, writer, http.StatusOK)
	})
	config := *executor.config
	config.Locale = "en-US"
	client := New(config)
	for _, testcase := range []struct {
		locale string
		want   string
	}{
		{locale: "", want: "en-US"},
		{locale: "zh_Hans_CN", want: "zh_Hans_CN"},
	} {
		_, err := Do[json.RawMessage](t.Context(), client, Request{
			Method: http.MethodGet, Path: "/public/ping",
			Options: api.RequestOptions{Locale: testcase.locale},
		})
		if err != nil {
			t.Fatalf("locale %q request failed: %v", testcase.locale, err)
		}
		if sentLocale := <-sentLocales; sentLocale != testcase.want {
			t.Fatalf("locale %q sent %q, want %q", testcase.locale, sentLocale, testcase.want)
		}
	}
}
