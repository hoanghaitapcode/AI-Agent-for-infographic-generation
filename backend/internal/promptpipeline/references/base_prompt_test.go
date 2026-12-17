package references_test

import (
	"strings"
	"testing"
	"text/template"

	"infocraft.local/api/internal/promptpipeline/references"
)

func TestImagePromptEmbedsDataOnceWithoutInterpretingIt(t *testing.T) {
	tmpl, err := template.New("image").Option("missingkey=error").Parse(references.BasePrompt())
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]string{
		"Layout": "comic-strip", "Variant": "selected-variant", "Style": "chalkboard",
		"AspectRatio": "16:9", "Language": "vi-VN", "TextMode": "minimal",
		"LayoutGuidance": "draw panels", "StyleGuidance": "draw in chalk",
		"Content": "48 người {{.Style}}", "TextLabels": "Điểm tin",
	}
	var out strings.Builder
	if err := tmpl.Execute(&out, data); err != nil {
		t.Fatal(err)
	}
	for field, value := range data {
		if strings.Count(out.String(), value) != 1 {
			t.Errorf("%s lost, duplicated or interpreted", field)
		}
	}
	data["TextMode"] = "none"
	out.Reset()
	if err := tmpl.Execute(&out, data); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), data["TextLabels"]) || !strings.Contains(out.String(), data["Content"]) || !strings.Contains(out.String(), "no visible text") {
		t.Fatal("no-text mode must suppress labels, not the facts")
	}
}
