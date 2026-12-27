package images

import (
	"encoding/json"
	"infocraft.local/api/internal/promptpipeline"
	"strings"
	"testing"
)

func TestFrozenApprovedCopy(t *testing.T) {
	d := &promptpipeline.PromptDesign{ContentVersion: 9, StudioPrompt: "secret\n## TEXT LABELS\n" + `{"title":"Học","sections":[{"id":"secret","textLabels":["Lập trình"],"quote":"secret"}]}`}
	c := transcript(d)
	if c == nil || c.ContentVersion != 9 || c.Sections[0].TextLabels[0] != "Lập trình" {
		t.Fatal(c)
	}
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), "secret") {
		t.Fatal("private data")
	}
	d.ContentVersion = 0
	if transcript(d) != nil {
		t.Fatal("quick must not qualify")
	}
	d.ContentVersion = 1
	d.StudioPrompt = "invalid"
	if transcript(d) != nil {
		t.Fatal("unavailable history")
	}
}
