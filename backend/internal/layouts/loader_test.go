package layouts

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestDiscoverLayout(t *testing.T) {
	const meta = `{"layouts":[{"id":"sample","vi":"Ví dụ","en":"Sample","instruction":"Draw."}],"variants":{"new-mode":{"vi":"Mới","instruction":"Use new mode."}}}`
	const doc = "# sample\n## Structure\nGrid\n## Best For\nLists\n## Text Placement\nTop\n## Visual Elements\nIcons\n## Variants\n| Variant | Focus | Emphasis |\n|---|---|---|\n| **New Mode** | Example | Labels |"
	load := func(m, d string) (*catalog, error) {
		return loadCatalog(fstest.MapFS{
			"metadata.json":        {Data: []byte(m)},
			"references/sample.md": {Data: []byte(d)},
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
		{"duplicate layout", strings.Replace(meta, "[", `[{"id":"sample","vi":"A","en":"A","instruction":"A"},`, 1), doc},
		{"missing file", strings.Replace(meta, "[", `[{"id":"extra","vi":"A","en":"A","instruction":"A"},`, 1), doc},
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
