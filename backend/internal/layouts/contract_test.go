package layouts

import (
	"crypto/sha256"
	"encoding/json"
	"testing"
)

func TestOptionsContract(t *testing.T) {
	raw, err := json.Marshal(Options())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("capabilities layouts SHA256: %x", sha256.Sum256(raw))
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatal(err)
	}
	for i, item := range items {
		option := Options()[i]
		variants, hasVariants := item["variants"]
		if hasVariants != (len(option.Variants) > 0) {
			t.Fatal(option.ID)
		}
		delete(item, "variants")
		checkFields(t, item, option.Layout)
		if hasVariants {
			var rows []map[string]json.RawMessage
			if err := json.Unmarshal(variants, &rows); err != nil || len(rows) != len(option.Variants) {
				t.Fatal(option.ID, err)
			}
			for j, row := range rows {
				v := option.Variants[j]
				checkFields(t, row, Layout{v.ID, v.VI, v.EN, v.Instruction})
			}
		}
	}
}

func checkFields(t *testing.T, fields map[string]json.RawMessage, want Layout) {
	t.Helper()
	if len(fields) != 4 {
		t.Fatal(fields)
	}
	for key, value := range map[string]string{"id": want.ID, "vi": want.VI, "en": want.EN, "instruction": want.Instruction} {
		var got string
		if json.Unmarshal(fields[key], &got) != nil || got != value {
			t.Errorf("%s: unexpected %s", want.ID, key)
		}
	}
}

func TestPlanningFormats(t *testing.T) {
	for format, id := range map[string]string{"list": "bento-grid", "process": "linear-progression", "timeline": "winding-roadmap", "comparison": "binary-comparison", "statistics": "dashboard", "unknown": ""} {
		if got := ForFormat(format); got.ID != id {
			t.Errorf("%s: got %q, want %q", format, got.ID, id)
		}
	}
}
