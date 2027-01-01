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

const (
	aspectTwoThree = "2:3"
	aspectCinema   = "2.35:1"
)

const (
	codeDesignAnalysisUnavailable = "design_analysis_unavailable"
	codeDesignContentInvalid      = "design_content_invalid"
	codeDesignPromptTooLong       = "design_prompt_too_long"
)

type generationDesign struct {
	AnalysisID string                       `json:"analysisId,omitempty"`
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

func prepareImageRequest(ctx context.Context, s *Service, job *Job) (GenerateRequest, error) {
	if job.paid != nil {
		return GenerateRequest{Prompt: job.paid.Prompt, Compiled: job.paid.Compiled, Styled: job.StyleID != "", IllustrationOnly: job.IllustrationOnly, Size: job.Size, Quality: job.Quality, IdempotencyKey: job.ProviderRequestKey}, nil
	}
	return prepareProviderInput(ctx, s, job, true)
}

func prepareProviderInput(ctx context.Context, s *Service, job *Job, allowAnalysis bool) (GenerateRequest, error) {
	req := GenerateRequest{
		Styled: job.StyleID != "", IllustrationOnly: job.IllustrationOnly, IdempotencyKey: job.ProviderRequestKey, Size: job.Size, Quality: job.Quality,
	}
	if job.IllustrationOnly && job.Kind != JobKindEdit {
		req.Prompt, req.Compiled = job.ProviderPrompt(job.Prompt), true
		return req, nil
	}
	design := job.design
	if design != nil && job.Kind != JobKindEdit && (design.Version != promptpipeline.CompilerVersion || design.OwnerID == "") {
		return GenerateRequest{}, designFailure(codeDesignAnalysisUnavailable)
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
	aspect := imageAspectRatio(job.Size)
	var prepared promptpipeline.PromptDesign
	if design.Approved != nil {
		if prompt := design.Approved.StudioPrompt; prompt != "" {
			if code := compiledPromptError(job, prompt); code != "" {
				return GenerateRequest{}, designFailure(code)
			}
			req.Prompt, req.Compiled = prompt, true
			return req, nil
		}
		aspect = aspectTwoThree
		prepared = *design.Approved
	} else {
		if s == nil {
			return GenerateRequest{}, designFailure(codeDesignAnalysisUnavailable)
		}
		resolve := s.designCache.Resolve
		if !allowAnalysis {
			resolve = s.designCache.Lookup
		}
		result, err := resolve(ctx, promptpipeline.DesignScope{
			OwnerID: design.OwnerID, ProjectID: job.ProjectID,
		}, promptpipeline.Input{Prompt: job.Prompt, Locale: design.Locale, OutputLanguage: design.Language})
		if err != nil || (!allowAnalysis && design.AnalysisID != "" && result.ID != design.AnalysisID) {
			if errors.Is(err, promptpipeline.ErrInvalidInput) {
				return GenerateRequest{}, designFailure(codeDesignContentInvalid)
			}
			return GenerateRequest{}, designFailure(codeDesignAnalysisUnavailable)
		}
		prepared = promptpipeline.PromptDesign{
			StructuredContent: result.Design.StructuredContent,
			PreservedFacts:    result.Design.Analysis.PreservedFacts,
			SourceLanguage:    result.Design.Analysis.SourceLanguage,
		}
	}
	prompt, err := promptpipeline.CompilePrompt(job.Selection, aspect, prepared)
	if err != nil {
		return GenerateRequest{}, designFailure(codeDesignContentInvalid)
	}
	if code := compiledPromptError(job, prompt); code != "" {
		return GenerateRequest{}, designFailure(code)
	}
	req.Prompt, req.Compiled = prompt, true
	return req, nil
}

func compiledPromptError(job *Job, prompt string) string {
	const openAIImagePromptMax = 32_000
	switch job.billing.Provider {
	case imagebilling.OpenAI:
		if utf8.RuneCountInString(prompt) > openAIImagePromptMax || len(prompt) > byokprovider.MaxPromptBytes {
			return codeDesignPromptTooLong
		}
	case imagebilling.Gemini:
		if len(prompt) > byokprovider.MaxPromptBytes {
			return codeDesignPromptTooLong
		}
	}
	return ""
}

func designFailure(code string) *ClassifiedError {
	switch code {
	case codeDesignContentInvalid:
		return &ClassifiedError{Code: code, Message: "The infographic content could not be prepared. Add or clarify the source text."}
	case codeDesignPromptTooLong:
		return &ClassifiedError{Code: code, Message: "The full prompt exceeds the selected image provider's limit. Shorten the source or choose another layout or style."}
	default:
		return &ClassifiedError{Code: codeDesignAnalysisUnavailable, Message: "Design analysis is temporarily unavailable. No image request was sent.", Retryable: true}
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
	// The UI exposes cinema dimensions (1280x544 and multiples) as 2.35:1.
	if x/a == 40 && y/a == 17 {
		return aspectCinema
	}
	return strconv.Itoa(x/a) + ":" + strconv.Itoa(y/a)
}
