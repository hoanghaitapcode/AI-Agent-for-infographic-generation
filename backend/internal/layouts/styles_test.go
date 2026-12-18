package layouts

import (
	"strings"
	"testing"
)

func TestStyles(t *testing.T) {
	seen := map[string]bool{}
	for _, style := range Styles() {
		if seen[style.ID] || style.ID == "" {
			t.Fatal(style.ID)
		}
		seen[style.ID] = true
		data, err := styleFiles.ReadFile("styles/" + style.ID + ".md")
		if err != nil {
			t.Fatal(err)
		}
		markdown := strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
		if !strings.HasPrefix(markdown, "# "+style.ID) || !strings.Contains(markdown, "## Typography") {
			t.Fatalf("incomplete Markdown for %s", style.ID)
		}
		for _, layout := range Options() {
			sel := Selection{StyleID: style.ID, LayoutID: layout.ID}
			t.Run(layout.ID+"/"+style.ID, func(t *testing.T) {
				studio := strings.Repeat("ắ", 10_000)
				if !sel.Accepts(studio) || sel.Accepts(studio+"x") {
					t.Fatal("style changed the Studio input limit")
				}
				for _, original := range []string{"Cô bé đi thăm bà.", strings.Repeat("ắ", 2000), studio} {
					got := sel.ProviderPrompt(original)
					baseline := Selection{LayoutID: layout.ID}.ProviderPrompt(original)
					if !strings.HasPrefix(got, baseline+"\n[Visual style:") {
						t.Fatal("style replaced layout guidance")
					}
					if !sel.Valid() || strings.Count(got, "[Visual style:") != 1 || !strings.HasPrefix(got, original) || strings.Count(got, markdown) != 1 {
						t.Fatal("invalid style, source or Markdown")
					}
					for _, key := range []string{"Structure", "Visual Elements", "Text Placement"} {
						if strings.Count(got, key+":\n") != 1 {
							t.Fatalf("missing or duplicated %s", key)
						}
					}
					placement := current.sections[layout.ID]["Text Placement"]
					if placement == "" || !strings.Contains(got, "Text Placement:\n"+placement) {
						t.Fatal("lost text placement instructions")
					}
				}
			})
		}
	}
	if len(seen) != 22 || len(Options()) != 21 || ValidStyle("bogus") {
		t.Fatal("catalog")
	}
}

func TestStyledVariantsAndLegacySuffix(t *testing.T) {
	for _, opt := range Options() {
		for _, v := range opt.Variants {
			sel := Selection{LayoutID: opt.ID, VariantID: v.ID}
			base := sel.ProviderPrompt("Hà Nội")
			sel.StyleID = "hand-drawn-edu"
			got := sel.ProviderPrompt("Hà Nội")
			if !strings.HasPrefix(got, base+"\n[Visual style:") || !strings.Contains(got, "Text Placement:\n"+v.specialize(current.sections[opt.ID]["Text Placement"])) {
				t.Fatal(opt.ID, v.ID)
			}
		}
	}
	sel := Selection{StyleID: "hand-drawn-edu"}
	for _, src := range []string{"Hà Nội", "Hà Nội\n\n[Layout: comic-strip] Story"} {
		if !strings.HasPrefix(sel.ProviderPrompt(src), Expand(src)+"\n[Visual style:") {
			t.Fatal(src)
		}
	}
}
