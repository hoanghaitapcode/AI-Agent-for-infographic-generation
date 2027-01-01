package images

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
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

type layoutCapture struct{ prompt string }

func (c *layoutCapture) Execute(_ context.Context, req GenerateRequest, _ string) (ImageResult, error) {
	c.prompt = req.Prompt
	return ImageResult{}, nil
}

func TestWorkerSendsOnlyCompatibleLayoutGuidance(t *testing.T) {
	capture := &layoutCapture{}
	worker := JobWorker{executor: capture}
	for _, tc := range []struct{ layout, variant, want, avoid string }{
		{"linear-progression", "process", "Step titles at each node", "date markers"},
		{"linear-progression", "timeline", "Event titles at each node", "Numbered steps"},
		{"binary-comparison", "pro-con", "Left side: Pro", "Transformation arrow"},
		{"binary-comparison", "before-after", "Transformation arrow", "VS symbol"},
		{"binary-comparison", "a-vs-b", "Left side: Item A", "Before/After"},
		{"hierarchical-layers", "concentric", "Decorative center element", "apex"},
		{"hierarchical-layers", "pyramid", "Multiple layers from apex to base", "periphery"},
		{"structural-breakdown", "exploded", "Exploded view", "cutaway"},
		{"structural-breakdown", "cross-section", "Cutaway view", "Exploded"},
		{"dense-modules", "free-flowing", "Module boundary markers (dotted frames)", "coordinate grids"},
		{"dense-modules", "grid-cell", "Module boundary markers (thick lines)", "dotted frames"},
		{"dense-modules", "coordinate-labeled", "Module boundary markers (coordinate grids)", "thick lines"},
	} {
		t.Run(tc.variant, func(t *testing.T) {
			job := &Job{Selection: layouts.Selection{LayoutID: tc.layout, VariantID: tc.variant}, Prompt: "Tái chế nhựa"}
			req, err := prepareImageRequest(t.Context(), worker.service, job)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := worker.executePreparedJob(t.Context(), job, req); err != nil {
				t.Fatal(err)
			}
			for _, rule := range []string{"Structure:", "Visual Elements:", "Text Placement:", tc.want} {
				if !strings.Contains(capture.prompt, rule) {
					t.Errorf("missing %s", rule)
				}
			}
			if strings.Contains(capture.prompt, tc.avoid) {
				t.Errorf("conflicting guidance %q", tc.avoid)
			}
		})
	}
}
