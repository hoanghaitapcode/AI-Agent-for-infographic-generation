package layouts

import "testing"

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
