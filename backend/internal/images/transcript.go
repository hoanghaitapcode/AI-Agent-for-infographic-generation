package images

import (
	"encoding/json"
	"strings"

	"infocraft.local/api/internal/promptpipeline"
)

type approvedCopy struct {
	ContentVersion int64  `json:"contentVersion"`
	Title          string `json:"title"`
	Sections       []struct {
		Heading    string   `json:"heading,omitempty"`
		TextLabels []string `json:"textLabels,omitempty"`
	} `json:"sections"`
}

// The final JSON block belongs to this job, even after the draft is edited.
// Do not include prompt notes, evidence or fields from the latest artifact.
func transcript(d *promptpipeline.PromptDesign) *approvedCopy {
	if d == nil || d.ContentVersion <= 0 {
		return nil
	}
	_, body, ok := strings.Cut(d.StudioPrompt, "\n## TEXT LABELS\n")
	var out approvedCopy
	if !ok || json.Unmarshal([]byte(body), &out) != nil || strings.TrimSpace(out.Title) == "" || out.Sections == nil {
		return nil
	}
	out.ContentVersion = d.ContentVersion
	return &out
}
