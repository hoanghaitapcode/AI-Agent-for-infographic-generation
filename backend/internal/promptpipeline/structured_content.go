// Package infographic separates what a design must say from the visual
// treatment used to render it. It does not hold credentials or own image jobs.
package promptpipeline

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"infocraft.local/api/internal/layouts"
)

var (
	ErrInvalidInput        = errors.New("invalid or insufficient infographic content")
	ErrInvalidDesign       = errors.New("invalid infographic analysis")
	ErrAnalysisUnavailable = errors.New("infographic analysis unavailable")
)

// Locale controls UI reasons, not the language of on-image text. The latter
// follows OutputLanguage, or the user's request/source when omitted.
type Input struct {
	Prompt         string `json:"prompt"`
	Locale         string `json:"locale"`
	OutputLanguage string `json:"outputLanguage,omitempty"`
}

type Analyzer interface {
	Analyze(context.Context, Input) (Design, error)
}

type Design struct {
	Analysis          Analysis          `json:"analysis"`
	StructuredContent StructuredContent `json:"structuredContent"`
	Recommendations   []Recommendation  `json:"recommendations"`
	// Set by the server only; the model cannot claim a suggestion source.
	RecommendationsFallback bool `json:"recommendationsFallback,omitempty"`
}

type Analysis struct {
	Topic              string   `json:"topic"`
	ContentType        string   `json:"contentType"`
	Audience           string   `json:"audience"`
	Complexity         string   `json:"complexity"`
	SourceLanguage     string   `json:"sourceLanguage"`
	OutputLanguage     string   `json:"outputLanguage"`
	LearningObjectives []string `json:"learningObjectives"`
	PreservedFacts     []string `json:"preservedFacts"`
}

type StructuredContent struct {
	Title              string    `json:"title"`
	Language           string    `json:"language"`
	TextMode           string    `json:"textMode"`
	Sections           []Section `json:"sections"`
	DesignInstructions []string  `json:"designInstructions,omitempty"`
}

type Section struct {
	ID                string   `json:"id"`
	Heading           string   `json:"heading"`
	Content           string   `json:"content"`
	VisualDescription string   `json:"visualDescription"`
	TextLabels        []string `json:"textLabels"`
	Dialogues         []string `json:"dialogues"`
	PreservedFacts    []string `json:"preservedFacts"`
}

type Recommendation struct {
	LayoutID  string `json:"layoutId"`
	VariantID string `json:"variantId,omitempty"`
	StyleID   string `json:"styleId"`
	Reason    string `json:"reason"`
}

var (
	languageCode = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z]{2,8})?$`)
	// Fail closed on common pasted credentials. Secrets must never become
	// model inputs, labels or cached metadata; never echo the offending text.
	credentialPattern = regexp.MustCompile(`(?i)(?:\b(?:sk-|github_pat_|gh[pousr]_|AIza)[a-z0-9_-]{12,}|\bbearer\s+[a-z0-9_.~-]{8,}|\b(?:api[ _-]?key|access[ _-]?token|password|client[ _-]?secret)["']?\s*[:=]\s*["']?[^\s"']{4,}|-----BEGIN [A-Z ]*PRIVATE KEY-----)`)
)

func cleanText(s string, limit int) bool {
	return len(s) <= utf8.UTFMax*limit && utf8.ValidString(s) && utf8.RuneCountInString(s) <= limit &&
		strings.TrimSpace(s) != "" && strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t'
	}) < 0 && !credentialPattern.MatchString(s)
}

// ValidSource permits numeric excerpts as well as prose.
func ValidSource(text string) bool { return cleanText(text, 24000) }

func ValidateInput(in Input) error {
	if (in.Locale != "vi" && in.Locale != "en") || in.OutputLanguage != "" && !languageCode.MatchString(in.OutputLanguage) ||
		!cleanText(in.Prompt, layouts.MaxPromptChars) || !strings.ContainsFunc(in.Prompt, unicode.IsLetter) {
		return ErrInvalidInput
	}
	return nil
}
