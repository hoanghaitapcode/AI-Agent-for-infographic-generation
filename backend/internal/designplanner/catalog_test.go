package designplanner

import (
	"infocraft.local/api/internal/layouts"
	"testing"
)

func TestCatalogCoverage(t *testing.T) {
	for _, l := range layouts.Options() {
		if layouts.LayoutPlanning(l.ID).Characters == 0 {
			t.Error(l.ID)
		}
	}
	for _, s := range layouts.Styles() {
		if layouts.StylePlanning(s.ID).Legibility == 0 {
			t.Error(s.ID)
		}
	}
}
