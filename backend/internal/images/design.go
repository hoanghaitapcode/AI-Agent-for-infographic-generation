package images

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"infocraft.local/api/internal/images/byokprovider"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/promptpipeline"
)

type generationDesign struct {
	SourceOnly bool                         `json:"sourceOnly,omitempty"`
	Version    int                          `json:"version"`
	OwnerID    string                       `json:"ownerId"`
	Locale     string                       `json:"locale,omitempty"`
	Language   string                       `json:"language,omitempty"`
	Approved   *promptpipeline.PromptDesign `json:"approved,omitempty"`
}

func (s *Service) SetDesignCache(cache *promptpipeline.DesignCache) {
	s.designCache = cache
}

func (s *Service) SuggestDesign(ctx context.Context, ownerID, projectID string, input promptpipeline.Input) (promptpipeline.DesignSnapshot, error) {
	if ownerID == "" || !s.repo.VerifyProjectOwner(ctx, projectID, ownerID) {
		return promptpipeline.DesignSnapshot{}, ErrProjectNotFound
	}
	input = promptpipeline.NormalizeInput(input)
	result, err := s.designCache.Resolve(ctx, promptpipeline.DesignScope{OwnerID: ownerID, ProjectID: projectID}, input)
	if errors.Is(err, promptpipeline.ErrAnalysisUnavailable) || errors.Is(err, promptpipeline.ErrInvalidDesign) {
		return promptpipeline.DesignSnapshot{Design: promptpipeline.Design{Recommendations: promptpipeline.FallbackRecommendations(input), RecommendationsFallback: true}}, nil
	}
	return result, err
}

func prepareImageRequest(job *Job) (GenerateRequest, error) {
	req := GenerateRequest{
		Styled: job.StyleID != "", IllustrationOnly: job.IllustrationOnly, IdempotencyKey: job.ProviderRequestKey, Size: job.Size, Quality: job.Quality,
	}
	if job.IllustrationOnly && job.Kind != JobKindEdit {
		req.Prompt, req.Compiled = job.ProviderPrompt(job.Prompt), true
		return req, nil
	}
	design := job.design
	if design != nil && job.Kind != JobKindEdit && (design.Version != promptpipeline.CompilerVersion || design.OwnerID == "") {
		return GenerateRequest{}, designFailure("design_analysis_unavailable")
	}
	if job.Kind != JobKindEdit && (design == nil || design.Approved == nil) {
		// Both BYOK and platform adapters get the same text-free prompt. Keep
		// the recoverable Studio plan unchanged on the persisted job.
		if prompt, ok := job.BackgroundPrompt(job.Prompt); ok {
			if code := compiledPromptError(job, prompt); code != "" {
				return GenerateRequest{}, designFailure(code)
			}
			req.Prompt, req.Compiled = prompt, true
			return req, nil
		}
	}
	if design == nil || job.Kind == JobKindEdit {
		req.Prompt = job.ProviderPrompt(job.Prompt)
		return req, nil
	}
	var prompt string
	var err error
	if design.Approved != nil && design.Approved.FrozenPrompt != "" {
		prompt = design.Approved.FrozenPrompt
	} else if design.Approved != nil {
		prompt, err = promptpipeline.CompilePrompt(job.Selection, "2:3", *design.Approved)
	} else {
		prompt, err = promptpipeline.CompileQuickPrompt(promptpipeline.Input{
			Prompt: job.Prompt, SourceOnly: design.SourceOnly, Locale: design.Locale, OutputLanguage: design.Language,
		}, job.Selection, imageAspectRatio(job.Size))
	}
	if err != nil {
		return GenerateRequest{}, designFailure("design_content_invalid")
	}
	if code := compiledPromptError(job, prompt); code != "" {
		return GenerateRequest{}, designFailure(code)
	}
	req.Prompt, req.Compiled = prompt, true
	return req, nil
}

// FitsGuidedPrompt checks the common limit across supported image providers.
func FitsGuidedPrompt(prompt string) bool {
	const openAIImagePromptMax = 32_000
	return utf8.RuneCountInString(prompt) <= openAIImagePromptMax && len(prompt) <= byokprovider.MaxPromptBytes
}

func compiledPromptError(job *Job, prompt string) string {
	switch job.billing.Provider {
	case imagebilling.OpenAI:
		if !FitsGuidedPrompt(prompt) {
			return "design_prompt_too_long"
		}
	case imagebilling.Gemini:
		if len(prompt) > byokprovider.MaxPromptBytes {
			return "design_prompt_too_long"
		}
	}
	return ""
}

func designFailure(code string) *ClassifiedError {
	switch code {
	case "design_content_invalid":
		return &ClassifiedError{Code: code, Message: "The infographic content could not be prepared. Add or clarify the source text."}
	case "design_prompt_too_long":
		return &ClassifiedError{Code: code, Message: "The full prompt exceeds the selected image provider's limit. Shorten the source or choose another layout or style."}
	default:
		return &ClassifiedError{Code: "design_analysis_unavailable", Message: "Design analysis is temporarily unavailable. No image request was sent.", Retryable: true}
	}
}

func imageAspectRatio(size string) string {
	width, height, ok := strings.Cut(size, "x")
	if !ok {
		return ""
	}
	x, errX := strconv.Atoi(width)
	y, errY := strconv.Atoi(height)
	if errX != nil || errY != nil || x < 1 || y < 1 {
		return ""
	}
	a, b := x, y
	for b != 0 {
		a, b = b, a%b
	}
	return strconv.Itoa(x/a) + ":" + strconv.Itoa(y/a)
}
