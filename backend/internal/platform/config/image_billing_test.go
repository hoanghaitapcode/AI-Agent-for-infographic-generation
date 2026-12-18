package config

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestGPTi2ResultOriginsRequireExactHTTPSOrigins(t *testing.T) {
	cfg, err := LoadRuntimeConfig(func(key string) string {
		if key == "GPTI2_RESULT_ORIGINS" {
			return "https://storage.example, https://another.example/"
		}
		return ""
	})
	if err != nil || strings.Join(cfg.GPTI2ResultOrigins, ",") != "https://storage.example,https://another.example" {
		t.Fatalf("valid origins rejected: %v", err)
	}
	for _, raw := range []string{"https://*.supabase.co", "http://storage.example", "https://storage.example/path", "https://user@storage.example", "https://storage.example?token=secret"} {
		_, err := LoadRuntimeConfig(func(key string) string {
			if key == "GPTI2_RESULT_ORIGINS" {
				return raw
			}
			return ""
		})
		if err == nil {
			t.Fatal("unsafe origin accepted")
		}
	}
}

func TestImageBillingConfigOptionalAndVersioned(t *testing.T) {
	cfg, err := LoadRuntimeConfig(func(string) string { return "" })
	if err != nil || cfg.ImageBYOKBatchEnabled || cfg.ImageBYOKEnabled || cfg.ImageCredentialKeys != nil || cfg.ImageProviderMode != ProviderModeUnavailable {
		t.Fatalf("legacy configuration changed: error=%v", err)
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	values := map[string]string{
		"IMAGE_CREDENTIAL_KEY_VERSION": "v2",
		"IMAGE_CREDENTIAL_KEYS":        fmt.Sprintf(`{"v1":%q,"v2":%q}`, key, key),
		"OPENAI_IMAGE_MODEL":           "image-test",
		"IMAGE_BYOK_ENABLED":           "true",
		"IMAGE_BYOK_BATCH_ENABLED":     "true",
	}
	cfg, err = LoadRuntimeConfig(func(k string) string { return values[k] })
	if err != nil || len(cfg.ImageCredentialKeys) != 2 || cfg.ImageCredentialKeyVersion != "v2" ||
		!cfg.ImageBYOKBatchEnabled || !cfg.ImageBYOKEnabled || cfg.ImageProviderMode != ProviderModeUnavailable || cfg.OpenAIImageModel != "image-test" {
		t.Fatalf("cannot configure BYOK independently: error=%v", err)
	}
}
func TestImageBillingConfigErrorsDoNotEchoKeys(t *testing.T) {
	for _, keyring := range []string{`{"other":"fake-secret-value"}`, `{"v1":"fake-secret-value"}`, "fake-secret-value"} {
		values := map[string]string{"IMAGE_CREDENTIAL_KEY_VERSION": "v1", "IMAGE_CREDENTIAL_KEYS": keyring}
		_, err := LoadRuntimeConfig(func(k string) string { return values[k] })
		if err == nil || strings.Contains(err.Error(), "fake-secret-value") {
			t.Fatal("expected a safe configuration error")
		}
	}
}
