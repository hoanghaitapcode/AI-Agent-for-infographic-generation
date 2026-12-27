package layouts

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestRecommendationReferences(t *testing.T) {
	for _, layout := range Options() {
		if LayoutDescription(layout.ID) == "" || BestFor(layout.ID) == "" {
			t.Errorf("missing selection hints for %s", layout.ID)
		}
	}
	for _, style := range Styles() {
		if StyleDescription(style.ID) == "" || StyleBestFor(style.ID) == "" {
			t.Errorf("missing selection hints for %s", style.ID)
		}
		if strings.Contains(StyleDescription(style.ID), "##") || strings.Contains(StyleBestFor(style.ID), "##") {
			t.Errorf("style %s exposes unrelated sections", style.ID)
		}
	}
	if !strings.Contains(StyleDescription("craft-handmade"), "paper craft") ||
		!strings.Contains(StyleBestFor("chalkboard"), "classroom") ||
		!strings.Contains(BestFor("dashboard"), "KPI") ||
		!strings.Contains(LayoutDescription("comic-strip"), "narrative") {
		t.Fatal("expected introductory text and Best For sections from the embedded catalog")
	}
	if LayoutDescription("other") != "" || StyleDescription("other") != "" || StyleBestFor("other") != "" {
		t.Fatal("unexpected recommendation hints for unknown IDs")
	}
}

func TestStyleMetadataMatchesReferences(t *testing.T) {
	const metadata = `{"order":1,"planner":{"domains":"general","audiences":"students","tones":"calm","traits":"flat","shapes":"grid","legibility":3},"id":"test-style","vi":"Mẫu","en":"Sample","group":1,"recommendedLayout":"bento-grid"}`
	const doc = "# test-style (DEFAULT)\r\n\r\nBrief description\r\n\r\n## Color Palette\r\nBlue\r\n## Visual Elements\r\nDots\r\n## Typography\r\nBold\r\n## Best For\r\nTutorials"
	load := func(meta, markdown string, extra bool) (*styleCatalog, error) {
		data := fstest.MapFS{}
		if markdown != "" {
			data["styles/test-style.md"] = &fstest.MapFile{Data: []byte("---\n" + meta + "\n---\n" + markdown)}
		}
		if extra {
			data["styles/orphan.md"] = &fstest.MapFile{Data: []byte(doc)}
		}
		return loadStyles(data, current)
	}
	if _, err := load(metadata, doc, false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, meta, doc string
		extra           bool
	}{
		{"no metadata", "", doc, false},
		{"unknown reference", metadata, doc, true},
		{"missing reference", metadata, "", false},
		{"duplicate ID", metadata + "," + metadata, doc, false},
		{"malformed ID", strings.Replace(metadata, "test-style", "../test-style", 1), doc, false},
		{"unknown layout", strings.Replace(metadata, "bento-grid", "timeline", 1), doc, false},
		{"invalid group", strings.Replace(metadata, `"group":1`, `"group":0`, 1), doc, false},
		{"empty label", strings.Replace(metadata, `"Sample"`, `" "`, 1), doc, false},
		{"title mismatch", metadata, strings.Replace(doc, "test-style", "other", 1), false},
		{"empty introduction", metadata, strings.Replace(doc, "Brief description", "", 1), false},
		{"missing typography", metadata, strings.Replace(doc, "Typography", "Other", 1), false},
		{"duplicate heading", metadata, doc + "\n## Typography\nSmall", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := load(tc.meta, tc.doc, tc.extra); err == nil {
				t.Fatal("accepted broken metadata or Markdown")
			}
		})
	}
}
