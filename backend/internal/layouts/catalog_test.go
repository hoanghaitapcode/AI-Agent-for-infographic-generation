package layouts

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestReferenceGuidance(t *testing.T) {
	for _, item := range Catalog {
		prompt := "Ứng dụng AI\n\n[Layout: " + item.ID + "] " + item.Instruction
		full := Expand(prompt)
		if BestFor(item.ID) == "" || !strings.HasPrefix(full, prompt) || Expand(full) != full {
			t.Fatalf("invalid reference for %s", item.ID)
		}
		for _, section := range []string{"Structure:", "Visual Elements:", "Text Placement:"} {
			if !strings.Contains(full, section) {
				t.Errorf("%s missing %s", item.ID, section)
			}
		}
		long := strings.Repeat("ạ", 2000-utf8.RuneCountInString(prompt)) + prompt
		if Expand(long) != long || utf8.RuneCountInString(full) > 2000 {
			t.Errorf("%s exceeds budget", item.ID)
		}
	}
}

func TestCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, item := range Catalog {
		if item.ID == "" || seen[item.ID] || item.VI == "" || item.EN == "" || item.Instruction == "" {
			t.Fatalf("duplicate or incomplete layout: %+v", item)
		}
		seen[item.ID] = true
	}
	if len(seen) != 21 {
		t.Fatalf("got %d layouts", len(seen))
	}
}
