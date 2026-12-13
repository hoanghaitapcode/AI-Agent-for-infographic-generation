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

func TestVariantPrompt(t *testing.T) {
	count := 0
	for _, layout := range Options() {
		prefix := "Nguồn\n\n[Layout: " + layout.ID + "] "
		if strings.Contains(Expand(prefix+layout.Instruction), "Variants:") {
			t.Fatal(layout.ID)
		}
		for _, v := range layout.Variants {
			count++
			prompt := prefix + "[Variant: " + v.ID + "] " + v.Instruction
			full := Expand(prompt)
			if !strings.HasSuffix(full, v.Focus) || Expand(full) != full {
				t.Fatal(v.ID)
			}
			for _, other := range layout.Variants {
				if other.ID != v.ID && strings.Contains(full, other.Focus) {
					t.Fatal(other.ID)
				}
			}
			long := strings.Repeat("ạ", 2000-utf8.RuneCountInString(prompt)) + prompt
			if Expand(long) != long {
				t.Fatal("overflow", v.ID)
			}
		}
	}
	if count != 12 {
		t.Fatal(count)
	}
	invalid := "Test\n\n[Layout: linear-progression] [Variant: pro-con] test"
	if Expand(invalid) != invalid {
		t.Fatal("foreign variant")
	}
}
