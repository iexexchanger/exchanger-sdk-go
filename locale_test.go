package exchanger_test

import (
	"strings"
	"testing"

	exchanger "github.com/iexexchanger/exchanger-sdk-go"
)

// TestConfiguredLocaleValidation applies the same 64-byte locale grammar
// during client construction, before a request can store an invalid header.
func TestConfiguredLocaleValidation(t *testing.T) {
	for _, locale := range []string{"", "en", "pt-BR", "zh_Hans_CN", strings.Repeat("a", 64)} {
		if _, err := exchanger.New(exchanger.Config{Origin: "https://example.test", Locale: locale}); err != nil {
			t.Errorf("valid locale %q was rejected: %v", locale, err)
		}
	}
	for _, locale := range []string{strings.Repeat("a", 65), "en--US", "en US", "en\r\nUS", "日本語"} {
		if _, err := exchanger.New(exchanger.Config{Origin: "https://example.test", Locale: locale}); err == nil {
			t.Errorf("invalid locale %q was accepted", locale)
		}
	}
}
