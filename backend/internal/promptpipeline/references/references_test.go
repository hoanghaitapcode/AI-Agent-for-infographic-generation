package references_test

import (
	"strings"
	"testing"

	"infocraft.local/api/internal/promptpipeline/references"
)

func TestAnalysisGuidanceForTheJSONContract(t *testing.T) {
	for _, tc := range []struct {
		guide string
		terms []string
	}{
		{references.AnalysisFramework(), []string{"preservedFacts", "learningObjectives", "insufficientContent", "recommendations", "locale"}},
		{references.StructuredContentTemplate(), []string{"structuredContent", "textMode", "standard", "minimal", "none", "visualDescription", "textLabels", "dialogues"}},
	} {
		for _, term := range tc.terms {
			if !strings.Contains(tc.guide, term) {
				t.Errorf("missing analysis guidance for %q", term)
			}
		}
		if strings.Contains(tc.guide, "Markdown only") || strings.Contains(tc.guide, "analysis.md") {
			t.Fatal("agent filesystem instructions leaked into the JSON contract")
		}
	}
}
