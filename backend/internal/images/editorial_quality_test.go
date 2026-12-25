package images

import (
	"strings"
	"testing"
)

func TestEditorialContract(t *testing.T) {
	for _, phrase := range []string{"degree", "workplaces", "cycle", "components", "one comparison group per shared criterion", "same named alternatives in the same order", "units", "sourceOnly"} {
		if !strings.Contains(editorialInstructions, phrase) {
			t.Error(phrase)
		}
	}
	for _, detail := range []string{"brief", "standard", "detailed"} {
		in := contentInput{Source: "15% của 80 hồ sơ", SourceOnly: true, Language: "vi", Detail: detail}
		d := mockContent(in)
		if !d.valid(in, true) {
			t.Fatal("sparse source rejected")
		}
		d.Sections[0].Items[0].Label = "51%"
		if d.valid(in, true) {
			t.Fatal("changed percentage")
		}
	}
}
