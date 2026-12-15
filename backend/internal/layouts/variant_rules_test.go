package layouts

import (
	"strings"
	"testing"
)

func TestVariantRulesMatchMarkdown(t *testing.T) {
	for _, layout := range Options() {
		for _, v := range layout.Variants {
			for rule, replacement := range v.rules {
				count := 0
				for _, key := range []string{"Structure", "Visual Elements", "Text Placement"} {
					for _, line := range strings.Split(current.sections[layout.ID][key], "\n") {
						if strings.TrimSpace(line) == "- "+rule {
							count++
						}
					}
				}
				if count != 1 || rule == replacement {
					t.Errorf("%s/%s: check override %q (%d matches)", layout.ID, v.ID, rule, count)
				}
			}
		}
	}
}

func TestOnlyExactBulletsChange(t *testing.T) {
	v := Variant{rules: map[string]string{"A or B": "A", "B only": ""}}
	if got := v.specialize("- A or B\r\n- B only\r\n- B only as an example\n- Other"); got != "- A\n- B only as an example\n- Other" {
		t.Fatal(got)
	}
}
