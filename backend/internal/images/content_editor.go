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
	Audience   string `json:"audience,omitempty"`
	Goal       string `json:"goal,omitempty"`
	Manual     bool   `json:"manual,omitempty"`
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
	Intent   *designplanner.Intent `json:"designIntent,omitempty"`
	Title    string                `json:"title"`
	Subtitle string                `json:"subtitle"`
	Audience string                `json:"audience"`
	Goal     string                `json:"goal"`
	Hero     string                `json:"hero"`
	Sections []contentSection      `json:"sections"`
	Missing  []string              `json:"missing"`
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
		"description": schema{"type": "string", "description": "Explain how, why or with which concrete result. Keep named examples, units and conditions. Omit only when the label is self-explanatory."},
		"quote":       str, "origin": schema{"type": "string", "enum": []string{"source", "user", "ai"}},
	})
	// JSON may omit an explanation. Go still serializes a string for the Studio editor.
	item["required"] = []string{"label", "origin", "quote"}
	taxonomy := func(key string) schema {
		return schema{"type": "string", "enum": strings.Fields(designplanner.Vocabulary[key])}
	}
	section := object(schema{
		"relationship": schema{"type": "string", "enum": relationships, "description": "Relation WITHIN the group only. Default independent. Use progression only for increasing levels, ordered for steps, paired for corresponding attributes, parts for components. Do not repeat the global relation by default."},
		"priority":     schema{"type": "string", "enum": []string{"high", "medium", "low"}}, "heading": schema{"type": "string", "description": "Short distinct criterion, stage, period or topic. Avoid repeated synonyms."}, "kind": schema{"type": "string", "enum": []string{"definition", "list", "process", "comparison"}}, "items": array(item)})
	sections := array(section)
	sections["description"] = "At most 10 groups."

	groups, perGroup := in.requestedCounts()
	if !in.SourceOnly {
		// Generate the label before its optional elaboration.
		item["propertyOrdering"] = []string{"label", "origin", "quote", "description"}
	}
	if groups > 0 {
		sections["minItems"], sections["maxItems"] = groups, groups
		items := section["properties"].(schema)["items"].(schema)
		if perGroup > 0 {
			items["minItems"], items["maxItems"] = perGroup, perGroup
		}
	}
	fields := item["properties"].(schema)
	if in.Source == "" {
		fields["origin"].(schema)["enum"] = []string{"ai", "user"}
		fields["quote"] = schema{"type": "string", "description": "Empty string for AI facts. For user evidence only, copy exact text from prompt, never translated."}
	} else if in.SourceOnly {
		fields["origin"].(schema)["enum"] = []string{"source"}
	}
	result := object(schema{
		"structure": taxonomy("structure"), "domain": taxonomy("domain"), "reader": taxonomy("audience"), "purpose": taxonomy("purpose"),
		"title": schema{"type": "string", "description": "Short subject title without a slogan or question."}, "subtitle": schema{"type": "string", "description": "One direct definition or takeaway in about 12 words. Leave empty if it repeats the title."}, "goal": schema{"type": "string", "description": "The reader outcome in one sentence."}, "audience": str, "sections": sections, "missing": array(str)})
	result["propertyOrdering"] = []string{"title", "audience", "goal", "structure", "subtitle", "sections", "missing", "domain", "reader", "purpose"}
	return result
}

func fits(s string, n int) bool {
	return s == "" || (promptpipeline.ValidSource(s) && utf8.RuneCountInString(s) <= n)
}

func (in contentInput) valid() bool {
	return fits(in.Audience, 240) && fits(in.Goal, 400) && slices.Contains([]string{"", "brief", "standard", "detailed"}, in.Detail) &&
		slices.Contains([]string{"", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "2.35:1"}, in.Aspect) &&
		(in.Source == "" || promptpipeline.ValidSource(in.Source)) &&
		(in.Prompt == "" || promptpipeline.ValidSource(in.Prompt)) &&
		(in.Language == "vi" || in.Language == "en") &&
		(in.Source != "" || in.Prompt != "" && !in.SourceOnly) &&
		utf8.RuneCountInString(in.Prompt) <= layouts.MaxPromptChars
}

func (d contentDraft) valid(in contentInput, final bool) bool {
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
	raw, err := g.requestEditorialJSON(ctx, in, in.editorialSystem(), editorialSchema(in))
	if err != nil {
		return contentDraft{}, err
	}
	return decodeContentDraft(in, raw)
}

func (g *GeminiEnhancer) requestEditorialJSON(ctx context.Context, in contentInput, system string, schema map[string]any) (string, error) {
	// Send editorial inputs only. Canvas dimensions stay local.
	input, err := json.Marshal(map[string]any{
		"audience": in.Audience, "goal": in.Goal, "prompt": in.Prompt, "source": in.Source, "sourceOnly": in.SourceOnly, "language": in.Language, "detail": in.Detail, "suggestedCharacters": in.suggestedCopy(),
	})
	if err != nil {
		return "", err
	}
	config := map[string]any{"responseMimeType": "application/json", "responseJsonSchema": schema, "maxOutputTokens": 8192}
	if strings.HasPrefix(g.cfg.Model, "gemini-3.") {
		config["thinkingConfig"] = map[string]string{"thinkingLevel": "MEDIUM"}
	}
	editor := *g
	editor.cfg.HTTPClient = g.editorialClient
	return editor.structuredJSON(ctx, system, string(input), config)
}

func decodeContentDraft(in contentInput, raw string) (contentDraft, error) {
	// Decode into a separate wire type so the model cannot set presentation
	// fields, hidden flags or recommendations, even in an off-schema response.
	var copy struct {
		Title, Subtitle, Audience, Goal, Structure, Domain, Reader, Purpose string
		Missing                                                             []string
		Sections                                                            []struct {
			Heading, Kind, Relationship, Priority string
			Items                                 []struct{ Label, Description, Origin, Quote string }
		}
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&copy) != nil || decoder.Decode(new(any)) != io.EOF || copy.Sections == nil {
		return contentDraft{}, errors.New("invalid editorial response")
	}
	intent := designplanner.ContentIntent(copy.Structure, copy.Domain, copy.Reader, copy.Purpose)
	draft := contentDraft{Title: copy.Title, Subtitle: copy.Subtitle, Audience: copy.Audience, Goal: copy.Goal, Intent: &intent, Missing: copy.Missing, Sections: []contentSection{}}
	for _, s := range copy.Sections {
		if s.Items == nil || s.Kind == "icon_grid" {
			return contentDraft{}, errors.New("invalid content group")
		}
		group := contentSection{Heading: s.Heading, Kind: s.Kind, Relationship: s.Relationship, Priority: s.Priority, Items: []contentItem{}}
		for _, v := range s.Items {
			group.Items = append(group.Items, contentItem{Label: v.Label, Description: v.Description, Origin: v.Origin, Quote: v.Quote})
		}
		draft.Sections = append(draft.Sections, group)
	}
	in.applyBrief(&draft)
	if !draft.valid(in, true) {
		return contentDraft{}, errors.New("invalid content draft")
	}
	return draft, nil
}

// Preserve explicit context while keeping model inferences for omitted fields.
func (in contentInput) applyBrief(d *contentDraft) {
	if in.Audience != "" {
		d.Audience = in.Audience
	}
	if in.Goal != "" {
		d.Goal = in.Goal
	}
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
	return contentDraft{Audience: in.Audience, Goal: in.Goal, Title: title, Sections: []contentSection{{Kind: "list", Items: items}}, Missing: []string{}}
}
