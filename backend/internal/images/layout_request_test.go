package images

import (
	"encoding/json"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"strings"
	"testing"
)

func TestLayoutRequestAndJobRecovery(t *testing.T) {
	prompt := strings.Repeat("ạ", 10000)
	selection := layouts.Selection{LayoutID: "linear-progression", VariantID: "process"}
	if !selection.Accepts(prompt) || selection.Accepts(prompt+"x") {
		t.Fatal("unexpected prompt limit")
	}
	for _, invalid := range []layouts.Selection{{VariantID: "process"}, {LayoutID: "unknown"}, {LayoutID: "hub-spoke", VariantID: "timeline"}} {
		if invalid.Accepts(prompt) {
			t.Fatal(invalid)
		}
	}
	payload := map[string]any{"prompt": prompt}
	job := Job{Prompt: prompt, Selection: selection}
	job.addSelection(payload)
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var req GenerateImageReq
	if err := json.Unmarshal(raw, &req); err != nil || req.Selection != selection || req.Prompt != prompt {
		t.Fatal("request changed", err)
	}
	restored := mapDBJobToJob(dbgen.Job{RequestPayload: raw})
	if restored.Prompt != prompt || restored.Selection != selection {
		t.Fatal("lost layout on restart")
	}
	provider := restored.ProviderPrompt(restored.Prompt)
	if !strings.HasPrefix(provider, prompt+"\n\n[Layout: linear-progression] [Variant: process]") || !strings.Contains(provider, "Action steps") || strings.Contains(provider, "Chronological events") {
		t.Fatal("wrong variant")
	}
	input := NormalizedGenerationInput{Prompt: prompt, Selection: selection}
	hash := computeGenerationFingerprint("project", input)
	input.VariantID = "timeline"
	if computeGenerationFingerprint("project", input) == hash {
		t.Fatal("variant change reused fingerprint")
	}
}
