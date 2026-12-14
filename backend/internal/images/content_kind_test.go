package images

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestContentKindUsesRequestedLocale(t *testing.T) {
	for _, tc := range []struct{ code, locale, want string }{
		{"sequence", "vi", "Quy trình gồm các bước tuần tự"},
		{"chronology", "vi", "Các sự kiện theo thời gian"},
		{"sequence", "en", "Step-by-step process"},
		{"Step-by-step process", "vi", "Quy trình gồm các bước tuần tự"},
		{"Các sự kiện theo thời gian", "en", "Chronological events"},
		{"linear-progression", "vi", "Tổng quan nội dung"},
		{"unknown", "en", "Content overview"},
	} {
		t.Run(tc.code+"-"+tc.locale, func(t *testing.T) {
			client := &http.Client{Transport: mockRoundTripper(func(r *http.Request) (*http.Response, error) {
				answer := fmt.Sprintf(`{"topic":"Recycling","kind":%q,"language":"en","summary":"Plastic recycling.","recommendations":[{"layoutId":"linear-progression","variantId":"process","reason":"Steps"}]}`, tc.code)
				encoded, _ := json.Marshal(answer)
				body := fmt.Sprintf(`{"candidates":[{"content":{"parts":[{"text":%s}]}}]}`, encoded)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			g := NewGeminiEnhancer(GeminiConfig{APIKey: "fake", HTTPClient: client})
			result, ok := g.reviewLayout(t.Context(), "Recycle plastic", tc.locale)
			if !ok || result.Kind != tc.want || result.Language != "en" || result.Recommendations[0].VariantID != "process" {
				t.Fatalf("unexpected review: %+v", result)
			}
		})
	}
}

func TestKindTranslations(t *testing.T) {
	seen := map[string]bool{}
	for _, kind := range contentKinds {
		for _, value := range []string{kind.code, kind.vi, kind.en} {
			if seen[value] || !validLabel(value, 90) {
				t.Fatal("missing or duplicate kind", value)
			}
			seen[value] = true
		}
	}
	for _, c := range layoutCases(t) {
		for _, locale := range []string{"vi", "en"} {
			if _, ok := localizedKind(c.Kind, locale); !ok {
				t.Fatal(c.ID, locale)
			}
		}
	}
}
