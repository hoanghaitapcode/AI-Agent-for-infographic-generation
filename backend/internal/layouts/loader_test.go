package layouts

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestDiscoverLayout(t *testing.T) {
	const meta = `{"order":1,"planner":{"structures":"overview","kinds":"list","shape":"grid","min":1,"max":4,"characters":500},"id":"sample","vi":"Ví dụ","en":"Sample","instruction":"Draw.","variants":{"new-mode":{"vi":"Mới","instruction":"Use new mode."}}}`
	const doc = "# sample\nSummary\n## Structure\nGrid\n## Best For\nLists\n## Text Placement\nTop\n## Visual Elements\nIcons\n## Variants\n| Variant | Focus | Emphasis |\n|---|---|---|\n| **New Mode** | Example | Labels |"
	load := func(m, d string) (*catalog, error) {
		return loadCatalog(fstest.MapFS{
			"references/sample.md": {Data: []byte("---\n" + m + "\n---\n" + d)},
		})
	}
	result, err := load(meta, doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.options) != 1 || result.options[0].ID != "sample" || len(result.options[0].Variants) != 1 || result.options[0].Variants[0].ID != "new-mode" || result.sections["sample"]["Best For"] != "Lists" {
		t.Fatal(result)
	}
	for _, tc := range []struct{ name, m, d string }{
		{"missing metadata", "{}", doc},
		{"wrong id", strings.Replace(meta, "sample", "other", 1), doc},
		{"unknown field", strings.Replace(meta, "order", "index", 1), doc},
		{"unknown variant", meta, strings.Replace(doc, "New Mode", "Unknown", 1)},
		{"missing section", meta, strings.Replace(doc, "Best For", "Notes", 1)},
		{"wrong title", meta, strings.Replace(doc, "sample", "other", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := load(tc.m, tc.d); err == nil {
				t.Fatal("accepted invalid catalog")
			}
		})
	}
}
