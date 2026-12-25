package images

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
)

//go:embed content_editor.md
var editorialInstructions string

type contentInput struct {
	Prompt     string `json:"prompt"`
	Source     string `json:"source"`
	Language   string `json:"language"`
	SourceOnly bool   `json:"sourceOnly"`
	Aspect     string `json:"aspect,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

// A writing target, never a limit on approved text or verbatim evidence.
func (in contentInput) copyTarget() int {
	target := 650
	switch in.Detail {
	case "brief":
		target = 420
	case "detailed":
		target = 850
	}
	if in.Source == "" && !in.SourceOnly && shortWorkflow.MatchString(in.Prompt) {
		target = 420
	}
	switch in.Aspect {
	case "2.35:1":
		return target * 7 / 10
	case "9:16", "2:3":
		return target * 9 / 10
	}
	return target
}

// Suggested range for drafting only. Never truncate or reject reviewed copy.
type copyRange struct {
	Low  int `json:"low,omitempty"`
	High int `json:"high"`
}

func (in contentInput) suggestedCopy() copyRange {
	target := in.copyTarget()
	if in.Detail == "brief" || shortWorkflow.MatchString(in.Prompt) {
		return copyRange{High: target}
	}
	r := copyRange{Low: target * 8 / 10, High: target * 12 / 10}
	if in.SourceOnly || in.Source != "" {
		r.Low = 0
	}
	return r
}

type contentDraft struct {
	LayoutCandidates []designplanner.Candidate `json:"layoutCandidates,omitempty"`
	StyleCandidates  []designplanner.Candidate `json:"styleCandidates,omitempty"`
	Intent           *designplanner.Intent     `json:"designIntent,omitempty"`
	Title            string                    `json:"title"`
	Subtitle         string                    `json:"subtitle"`
	Audience         string                    `json:"audience"`
	Goal             string                    `json:"goal"`
	Hero             string                    `json:"hero"`
	Sections         []contentSection          `json:"sections"`
	Missing          []string                  `json:"missing"`
}
type contentSection struct {
	Relationship string        `json:"relationship,omitempty"`
	Priority     string        `json:"priority,omitempty"`
	Heading      string        `json:"heading"`
	Kind         string        `json:"kind"`
	Visual       string        `json:"visual"`
	Excluded     bool          `json:"excluded,omitempty"`
	Items        []contentItem `json:"items"`
}
type contentItem struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Origin      string `json:"origin"`
	Quote       string `json:"quote"`
	Excluded    bool   `json:"excluded,omitempty"`
}

var relationships = []string{"independent", "ordered", "progression", "paired", "parts", "cycle", "timeline"}

var sectionKinds = []string{"definition", "list", "icon_grid", "process", "comparison"}

// Constrain only explicit counts of top-level groups, never counts of steps or examples.
var exactSections = regexp.MustCompile(`(?i)(?:^|[[:space:]])(?:đúng|chính xác|exactly)\s+([1-9]|10)\s+(?:nhóm|phần|sections?|groups?)(?:[[:space:],.:!?]|$)`)

func editorialSchema(in contentInput) map[string]any {
	type schema = map[string]any
	str := schema{"type": "string"}
	object := func(fields schema) schema {
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		return schema{"type": "object", "properties": fields, "required": keys}
	}
	array := func(item schema) schema { return schema{"type": "array", "items": item} }
	// Give the model field-local guidance without imposing quotas on sparse or sourced copy.
	item := object(schema{
		"label":       schema{"type": "string", "description": "A concrete self-contained idea. Preserve required values and units."},
		"description": schema{"type": "string", "description": "Explain the mechanism, example, use, condition or result behind an important label. Use an empty string for a self-explanatory name or if explanation would only repeat it. Preserve required details and evidence."},
		"quote":       str, "origin": schema{"type": "string", "enum": []string{"source", "user", "ai"}},
	})
	intent := schema{}
	for key, values := range designplanner.Vocabulary {
		intent[key] = schema{"type": "string", "enum": strings.Fields(values)}
	}
	section := object(schema{
		"relationship": schema{"type": "string", "enum": relationships, "description": "Relation WITHIN the group only. Default independent. Use progression only for increasing levels, ordered for steps, paired for corresponding attributes, parts for components. Do not repeat the global relation by default."},
		"priority":     schema{"type": "string", "enum": []string{"high", "medium", "low"}}, "heading": schema{"type": "string", "description": "Short distinct criterion, stage, period or topic. Avoid repeated synonyms."}, "kind": schema{"type": "string", "enum": sectionKinds}, "visual": schema{"type": "string", "description": "One drawable object or interaction for this group. Avoid ungrounded numerical charts."}, "items": array(item)})
	sections := array(section)
	sections["description"] = "One section per reader question, shared comparison criterion or requested period. Keep explicit deliverables. Preserve sparse evidence without padding. Use at most 10 groups."

	focus := in.focus()
	if purpose := in.overviewType(); purpose != "" {
		intent["structure"].(schema)["enum"] = []string{"overview"}
		intent["purpose"].(schema)["enum"] = []string{purpose}
		if purpose == "overview" {
			section["properties"].(schema)["relationship"].(schema)["enum"] = []string{"independent", "parts"}
		}
	}
	if !in.SourceOnly {
		// Generate the label before its optional elaboration.
		item["propertyOrdering"] = []string{"label", "description", "origin", "quote"}
	}
	if focus.groups > 0 {
		sections["minItems"], sections["maxItems"] = focus.groups, focus.groups
		items := section["properties"].(schema)["items"].(schema)
		if focus.minItems > 0 {
			items["minItems"], items["maxItems"] = focus.minItems, focus.maxItems
		}
	}
	if focus.outline != "" {
		sections["description"] = focus.outline
	}
	fields := item["properties"].(schema)
	if focus.label != "" {
		fields["label"].(schema)["description"] = focus.label
	}
	// An optional explanation can add evidence even to a short label.
	if focus.detail != "" {
		fields["description"].(schema)["description"] = focus.detail
	}
	desc := fields["description"].(schema)
	desc["description"] = desc["description"].(string) + " " + in.detailGuidance()
	if in.Source == "" {
		fields["origin"].(schema)["enum"] = []string{"ai", "user"}
		fields["quote"] = schema{"type": "string", "description": "Empty string for AI facts. For user evidence only, copy exact text from prompt, never translated."}
	} else if in.SourceOnly {
		fields["origin"].(schema)["enum"] = []string{"source"}
	}
	candidates := func(ids []string) schema {
		a := array(object(schema{"id": schema{"type": "string", "enum": ids}, "reason": str}))
		a["maxItems"] = 3
		return a
	}
	return object(schema{"layoutCandidates": candidates(layoutIDs), "styleCandidates": candidates(styleIDs), "designIntent": object(intent), "title": schema{"type": "string", "description": "Short subject title without a slogan or question."}, "subtitle": schema{"type": "string", "description": "One direct definition or takeaway in about 12 words. Leave empty if it repeats the title."}, "hero": str, "goal": schema{"type": "string", "description": "The practical question this page answers, including all required angles."}, "audience": str, "sections": sections, "missing": array(str)})
}

func (in contentInput) valid() bool {
	return slices.Contains([]string{"", "brief", "standard", "detailed"}, in.Detail) &&
		slices.Contains([]string{"", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "2.35:1"}, in.Aspect) &&
		(in.Source == "" || promptpipeline.ValidSource(in.Source)) &&
		(in.Prompt == "" || promptpipeline.ValidSource(in.Prompt)) &&
		(in.Language == "vi" || in.Language == "en") &&
		(in.Source != "" || in.Prompt != "" && !in.SourceOnly) &&
		utf8.RuneCountInString(in.Prompt) <= layouts.MaxPromptChars
}

func (d contentDraft) valid(in contentInput, final bool) bool {
	fits := func(s string, n int) bool {
		return s == "" || (promptpipeline.ValidSource(s) && utf8.RuneCountInString(s) <= n)
	}
	printable := func(s string, n int) bool { return fits(s, n) && (!in.SourceOnly || strings.Contains(in.Source, s)) }
	if d.Intent != nil && !d.Intent.Valid() {
		return false
	}
	if d.Sections == nil || d.Missing == nil || len(d.Sections) > 10 || len(d.Missing) > 12 ||
		final && strings.TrimSpace(d.Title) == "" || !printable(d.Title, 160) || !printable(d.Subtitle, 240) ||
		!fits(d.Hero, 600) || !fits(d.Goal, 400) || !fits(d.Audience, 240) {
		return false
	}
	for _, s := range d.Missing {
		if !fits(s, 400) {
			return false
		}
	}
	count := 0
	for _, s := range d.Sections {
		if s.Relationship != "" && !slices.Contains(relationships, s.Relationship) {
			return false
		}
		if s.Priority != "" && !slices.Contains([]string{"high", "medium", "low"}, s.Priority) {
			return false
		}
		count += len(s.Items)
		if count > 48 || s.Items == nil || !slices.Contains(sectionKinds, s.Kind) || !fits(s.Visual, 400) || !printable(s.Heading, 120) {
			return false
		}
		for _, i := range s.Items {
			if !printable(i.Label, 160) || !printable(i.Description, 320) || !fits(i.Quote, 1000) || final && !s.Excluded && !i.Excluded && strings.TrimSpace(i.Label) == "" {
				return false
			}
			if !final && i.Label == "" && i.Description == "" && i.Quote == "" && i.Origin == "source" {
				continue
			}
			if in.SourceOnly && (i.Origin != "source" || !strings.Contains(i.Quote, i.Label) || !strings.Contains(i.Quote, i.Description)) {
				return false
			}
			switch i.Origin {
			case "source":
				if strings.TrimSpace(i.Quote) == "" || !strings.Contains(in.Source, i.Quote) {
					return false
				}
			case "user":
				if i.Quote != "" && !strings.Contains(in.Prompt, i.Quote) {
					return false
				}
			case "ai":
				if i.Quote != "" {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

func (g *GeminiEnhancer) analyzeContent(ctx context.Context, in contentInput) (contentDraft, error) {
	if g == nil {
		return contentDraft{}, ErrGeminiKeyMissing
	}
	input, err := json.Marshal(struct {
		contentInput
		Range copyRange `json:"suggestedCharacters"`
	}{in, in.suggestedCopy()})
	if err != nil {
		return contentDraft{}, err
	}
	config := map[string]any{"responseMimeType": "application/json", "responseJsonSchema": editorialSchema(in), "maxOutputTokens": 8192}
	if strings.HasPrefix(g.cfg.Model, "gemini-3.") {
		config["thinkingConfig"] = map[string]string{"thinkingLevel": "MEDIUM"}
	}
	editor := *g
	editor.cfg.HTTPClient = g.editorialClient
	raw, err := editor.structuredJSON(ctx, in.editorialSystem(), string(input), config)
	if err != nil {
		return contentDraft{}, err
	}
	var draft contentDraft
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&draft) != nil || decoder.Decode(new(any)) != io.EOF || !draft.valid(in, true) {
		return contentDraft{}, errors.New("invalid content draft")
	}
	draft.LayoutCandidates = filterCandidates(draft.LayoutCandidates, layoutIDs)
	draft.StyleCandidates = filterCandidates(draft.StyleCandidates, styleIDs)
	return draft, nil
}

// Local providers use input excerpts so the review path works without Gemini.
func mockContent(in contentInput) contentDraft {
	text, origin := in.Prompt, "user"
	if in.Source != "" {
		text, origin = in.Source, "source"
	}
	items := []contentItem{}
	for _, word := range strings.Fields(text) {
		if len(items) == 8 {
			break
		}
		label := string([]rune(word)[:min(80, utf8.RuneCountInString(word))])
		items = append(items, contentItem{Label: label, Origin: origin, Quote: label})
	}
	title := string([]rune(text)[:min(80, utf8.RuneCountInString(text))])
	return contentDraft{Title: title, Sections: []contentSection{{Kind: "list", Items: items}}, Missing: []string{}}
}
