package layouts

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStyles(t *testing.T) {
	seen := map[string]bool{}
	for _, style := range Styles() {
		if seen[style.ID] || style.guidance == "" || style.ID == "" {
			t.Fatal(style.ID)
		}
		seen[style.ID] = true
		for _, layout := range Options() {
			sel := Selection{StyleID: style.ID, LayoutID: layout.ID}
			original := strings.Repeat("ắ", 2000)
			got := sel.ProviderPrompt(original)
			if !sel.Valid() || strings.Count(got, "[Visual style:") != 1 || !strings.Contains(got, layout.ID) || !strings.HasPrefix(got, original) || utf8.RuneCountInString(got) > 3500 {
				t.Fatal(sel)
			}
		}
	}
	if len(seen) != 22 || len(Options()) != 21 || ValidStyle("bogus") {
		t.Fatal("catalog")
	}
}
