package mcp

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/identity"
)

type suggestInput struct {
	Title            string   `json:"title,omitempty" jsonschema:"Required when requesting layouts: proposed title in the user's language, up to 80 characters."`
	Content          []string `json:"content,omitempty" jsonschema:"Required when requesting layouts: one to four points, up to 90 characters each. Preserve numbers and units."`
	PreferredLayout  string   `json:"preferredLayout,omitempty" jsonschema:"Layout ID explicitly requested by the user. PNG supports catalog IDs such as comic-strip; Editor uses stacked or columns."`
	Prompt           string   `json:"prompt,omitempty" jsonschema:"Optional original infographic request, up to 600 characters. Include context about comparisons, chronological steps or sections."`
	Output           string   `json:"output,omitempty" jsonschema:"User-selected output: png for a complete provider image, editor for draggable layers. Omit only to ask the user to choose an output first."`
	UserOutputChoice string   `json:"userOutputChoice,omitempty" jsonschema:"Quote the option the user explicitly selected for THIS design, e.g. PNG, Canvas Editor, 1 or 2. Omit if the user merely asked to create an image."`
	VariantID        string   `json:"variantId,omitempty" jsonschema:"Catalog variant when the user explicitly asks for it."`
	Locale           string   `json:"locale,omitempty" jsonschema:"Language for layout labels and recommendations: vi or en. Defaults to vi."`
}

type suggestionChoice struct {
	ID          string          `json:"id"`
	Description string          `json:"description,omitempty"`
	Label       string          `json:"label,omitempty"`
	VariantID   string          `json:"variantId,omitempty"`
	Variants    []layoutVariant `json:"variants,omitempty"`
}

type layoutVariant struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type suggestionResult struct {
	Question             string             `json:"question,omitempty"`
	Layouts              []suggestionChoice `json:"layouts,omitempty"`
	RecommendedLayout    string             `json:"recommendedLayout,omitempty"`
	RecommendedVariantID string             `json:"recommendedVariantId,omitempty"`
	AvailableLayouts     []suggestionChoice `json:"availableLayouts,omitempty"`
	Output               string             `json:"output,omitempty"`
	Planner              string             `json:"planner,omitempty"`
	Outputs              []suggestionChoice `json:"outputs"`
}

func (s *service) suggest(ctx context.Context, _ *sdk.CallToolRequest, in suggestInput) (*sdk.CallToolResult, suggestionResult, error) {
	if owner, ok := identity.UserID(ctx); !ok || !owner.Valid {
		return nil, suggestionResult{}, errors.New("unauthenticated: An InfoCraft account is required.")
	}
	prompt := strings.TrimSpace(in.Prompt)
	if utf8.RuneCountInString(prompt) > 600 || strings.ContainsRune(prompt, 0) {
		return nil, suggestionResult{}, errors.New("invalid_request: Optional layout prompt must be up to 600 characters.")
	}
	if in.Locale == "" {
		in.Locale = "vi"
	} else if in.Locale != "vi" && in.Locale != "en" {
		return nil, suggestionResult{}, errors.New("invalid_request: locale must be vi or en.")
	}
	result := suggestionResult{Outputs: []suggestionChoice{
		{ID: outputPNG, Description: "Have the provider draw the full image using a Studio layout from the catalog."},
		{ID: outputEditor, Description: "Open a Canvas Editor with movable text and illustration layers."},
	}}
	if in.Output != "" && in.Output != outputPNG && in.Output != outputEditor {
		return nil, suggestionResult{}, errors.New("invalid_request: output must be png or editor.")
	}
	if in.Output == "" || !confirmsOutput(in.Output, in.UserOutputChoice) {
		result.Question = "Bạn muốn nhận (1) ảnh PNG hoàn chỉnh hay (2) mở Canvas Editor để kéo thả và sửa chữ?"
		if in.Locale == "en" {
			result.Question = "Would you like (1) a finished PNG or (2) Canvas Editor with movable, editable text?"
		}
		return nil, result, nil
	}
	input := createInput{Title: in.Title, Content: in.Content, Layout: in.PreferredLayout, Prompt: prompt}
	if err := input.normalizeDesign(); err != nil {
		return nil, suggestionResult{}, err
	}
	result.Output = in.Output
	switch in.Output {
	case outputEditor:
		if in.VariantID != "" || (input.Layout != layoutAuto && input.Layout != layoutStacked && input.Layout != layoutColumns) {
			return nil, suggestionResult{}, errors.New("invalid_request: Canvas Editor layouts are stacked or columns.")
		}
		result.Layouts, result.RecommendedLayout, result.Planner = s.suggestEditor(ctx, input)
	case outputPNG:
		if (input.Layout != layoutAuto || in.VariantID != "") && !validPNGLayout(input.Layout, in.VariantID) {
			return nil, suggestionResult{}, errors.New("invalid_request: Unknown PNG layout or variant.")
		}
		if input.Layout == layoutColumns && len(input.Content) == 1 {
			return nil, suggestionResult{}, errors.New("invalid_request: Two columns require at least two points.")
		}
		result.AvailableLayouts = catalogChoices(in.Locale)
		result.Layouts, result.Planner = s.suggestPNG(ctx, input, in, result.AvailableLayouts)
		result.RecommendedLayout = result.Layouts[0].ID
		result.RecommendedVariantID = result.Layouts[0].VariantID
	}
	return nil, result, nil
}

// The client quotes the selected option, including a numeric reply to our numbered question.
func confirmsOutput(output, choice string) bool {
	words := layoutWords(choice)
	png := words == " 1 " || containsLayoutPhrase(words, "png", "ảnh hoàn chỉnh", "ảnh hoàn thiện", "finished image")
	editor := words == " 2 " || containsLayoutPhrase(words, "editor", "canvas", "kéo thả", "editable layers")
	return (output == outputPNG && png && !editor) || (output == outputEditor && editor && !png)
}

func (s *service) suggestEditor(ctx context.Context, input createInput) ([]suggestionChoice, string, string) {
	choices := []suggestionChoice{{ID: layoutStacked, Description: "Illustration above the content, with points stacked in one column."}}
	if len(input.Content) > 1 {
		choices = append(choices, suggestionChoice{ID: layoutColumns, Description: "Illustration above the content, with points arranged in two columns."})
	}
	plan := rulesPlan(input)
	if len(choices) == 1 {
		plan.Layout = layoutStacked
	} else {
		plan = s.planDesign(ctx, input)
		if plan.Layout == layoutColumns {
			choices[0], choices[1] = choices[1], choices[0]
		}
	}
	return choices, plan.Layout, plan.Source
}

func catalogChoices(locale string) []suggestionChoice {
	options := layouts.Options()
	available := make([]suggestionChoice, 0, len(options))
	for _, option := range options {
		choice := suggestionChoice{ID: option.ID, Label: option.VI}
		if locale == "en" {
			choice.Label = option.EN
		}
		for _, variant := range option.Variants {
			label := variant.VI
			if locale == "en" {
				label = variant.EN
			}
			choice.Variants = append(choice.Variants, layoutVariant{ID: variant.ID, Label: label})
		}
		available = append(available, choice)
	}
	return available
}

func (s *service) suggestPNG(ctx context.Context, input createInput, request suggestInput, available []suggestionChoice) ([]suggestionChoice, string) {
	byID := make(map[string]suggestionChoice, len(available))
	for _, option := range available {
		byID[option.ID] = option
	}
	if input.Layout != layoutAuto {
		selected, ok := byID[input.Layout]
		if !ok {
			selected = suggestionChoice{ID: input.Layout, Label: input.Layout}
		}
		selected.VariantID = request.VariantID
		return []suggestionChoice{selected}, plannerRules
	}
	if s.integrations.PlanJSON != nil {
		bounded, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		source := input.Title + "\n" + strings.Join(input.Content, "\n") + "\n" + input.Prompt
		ranked := images.RecommendInfographicLayouts(bounded, s.integrations.PlanJSON, source, request.Locale)
		if len(ranked) > 0 && bounded.Err() == nil {
			choices := make([]suggestionChoice, 0, len(ranked))
			for _, item := range ranked {
				choice := byID[item.LayoutID]
				choice.Description, choice.VariantID = item.Reason, item.VariantID
				choices = append(choices, choice)
			}
			return choices, providerGemini
		}
	}

	topic := layoutWords(input.Title + " " + input.Prompt)
	ranking := []string{"bento-grid", "hub-spoke"}
	switch {
	case containsLayoutPhrase(topic, "câu chuyện", "cổ tích", "truyện", "chuyện", "story", "fairy tale"):
		ranking = []string{"comic-strip", "story-mountain"}
	case containsLayoutPhrase(topic, "dòng thời gian", "lộ trình", "timeline", "roadmap"):
		ranking = []string{"winding-roadmap", "linear-progression"}
	case containsLayoutPhrase(topic, "quy trình", "các bước", "process", "steps"):
		ranking = []string{"linear-progression", "winding-roadmap"}
	case containsLayoutPhrase(topic, "so sánh", "đối chiếu", "compare", "comparison", "versus"):
		ranking = []string{"binary-comparison", "comparison-matrix"}
	}
	return []suggestionChoice{byID[ranking[0]], byID[ranking[1]]}, plannerRules
}
