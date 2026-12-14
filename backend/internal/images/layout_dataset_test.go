package images

import (
	"encoding/csv"
	"os"
	"strings"
	"testing"

	"infocraft.local/api/internal/layouts"
)

type evalCase struct{ ID, Locale, Layout, Variant, Alternative, Kind, Topic, Prompt string }

func layoutCases(t *testing.T) []evalCase {
	t.Helper()
	f, err := os.Open("testdata/layout_eval.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = '\t'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 2 || strings.Join(rows[0], " ") != "id locale layout variant alternative kind topic prompt" {
		t.Fatal("invalid dataset header")
	}
	var cases []evalCase
	seen := map[string]bool{}
	counts := map[string]int{}
	variants := map[string]bool{}
	for _, row := range rows[1:] {
		c := evalCase{row[0], row[1], row[2], row[3], row[4], row[5], row[6], row[7]}
		sel := layouts.Selection{LayoutID: c.Layout, VariantID: c.Variant}
		alt := layouts.Selection{LayoutID: c.Alternative}
		if !sel.Valid() || !alt.Valid() || c.Alternative == c.Layout || c.Layout == "" || c.ID == "" || seen[c.ID] || seen[c.Prompt] || !validLabel(c.Prompt, layouts.MaxPromptChars) || c.Topic == "" || c.Kind == "" || (c.Locale != "vi" && c.Locale != "en") {
			t.Fatalf("invalid or duplicate case %s", c.ID)
		}
		seen[c.ID], seen[c.Prompt] = true, true
		counts[c.Layout]++
		variants[c.Layout+"/"+c.Variant] = true
		cases = append(cases, c)
	}
	for _, o := range layouts.Options() {
		if counts[o.ID] < 3 || len(o.Variants) > 0 && variants[o.ID+"/"] {
			t.Fatalf("missing examples or variant for %s", o.ID)
		}
		for _, v := range o.Variants {
			if !variants[o.ID+"/"+v.ID] {
				t.Fatalf("missing variant %s/%s", o.ID, v.ID)
			}
		}
	}
	return cases
}
func TestLayoutDataset(t *testing.T) { t.Logf("%d cases", len(layoutCases(t))) }
