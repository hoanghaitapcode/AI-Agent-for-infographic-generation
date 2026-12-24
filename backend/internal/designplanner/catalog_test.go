package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"testing"
)

func TestCatalogCoverage(t *testing.T) {
	if len(layouts.Options()) != len(layoutsByID) || len(layouts.Styles()) != len(stylesByID) {
		t.Fatal("catalog drift")
	}
	for _, l := range layouts.Options() {
		if layoutsByID[l.ID].characters == 0 {
			t.Error(l.ID)
		}
	}
	for _, s := range layouts.Styles() {
		if stylesByID[s.ID].legibility == 0 {
			t.Error(s.ID)
		}
	}
}
