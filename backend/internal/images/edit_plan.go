package images

import (
	"encoding/json"
	"image"
)

// Unlike a replay key, the quote binds both the verified asset and its parent version.
func (input NormalizedGenerationInput) editQuoteBinding(scope GenerationScope) string {
	raw, _ := json.Marshal([]any{scope.ProjectID, input.ArtifactID, input.SourceAssetID, input.SourceVersionID, input.Prompt, input.Selection, input.Region})
	return string(raw)
}

type editPlan struct {
	prompt     string
	size       string
	references int
	geometry   regionPlan
}

// Quote and dispatch use the same instructions and geometry. Paid jobs already
// carry the approved prompt, but still need geometry for cropping and masking.
func (job *Job) planEdit(bounds image.Rectangle, req GenerateRequest) editPlan {
	plan := editPlan{prompt: req.Prompt, size: req.Size}
	if job.Region != nil {
		plan.geometry = job.Region.plan(bounds)
		plan.size = plan.geometry.size
		if job.hasReferences() {
			plan.references = len(job.Region.Composition.AssetIDs)
		}
	}
	if job.paid != nil {
		return plan
	}
	if job.Region != nil {
		plan.prompt = plan.geometry.prompt(bounds, req.Prompt)
	}
	plan.prompt = editPrompt(plan.prompt, job.Region)
	return plan
}

func editPrompt(prompt string, region *EditRegion) string {
	prompt += "\n\nBlend changes naturally into the original image. Match scale, perspective, lighting, shadows and texture unless explicitly changed. Preserve unrelated text and layout."
	if region != nil {
		prompt += " Only selected pixels will be kept. Complete transitions inside each selection. Continue contours exactly where they cross the boundary, with no cut lines or halos. For body parts, match the existing pose, joint position and width, continuing skin or fur seamlessly."
	}
	if region != nil && region.Composition != nil {
		prompt += " Preserve each reference subject's distinctive features while adapting its angle and lighting to the base image. Omit reference backgrounds unless requested."
	}
	return prompt
}
