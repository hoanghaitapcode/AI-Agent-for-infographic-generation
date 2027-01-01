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

const fieldQuote = "quote"

const (
	fieldLabel     = "label"
	fieldOrigin    = "origin"
	fieldGoal      = "goal"
	fieldSections  = "sections"
	schemaRequired = "required"
)

const (
	schemaType        = "type"
	schemaProperties  = "properties"
	schemaItems       = "items"
	schemaEnum        = "enum"
	schemaDescription = "description"
)

const (
	detailBrief       = "brief"
	sectionList       = "list"
	sectionProcess    = "process"
	sectionComparison = "comparison"
	originUser        = "user"
	originSource      = "source"
	fieldAudience     = "audience"
	fieldTitle        = "title"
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
	case detailBrief:
		target = 420
	case "detailed":
		target = 850
	}
	if in.Source == "" && !in.SourceOnly && shortWorkflow.MatchString(in.Prompt) {
		target = 420
	}
	switch in.Aspect {
	case aspectCinema:
		return target * 7 / 10
	case "9:16", aspectTwoThree:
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
	if in.Detail == detailBrief || shortWorkflow.MatchString(in.Prompt) {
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

var sectionKinds = []string{"definition", sectionList, "icon_grid", sectionProcess, sectionComparison}

// Constrain only explicit counts of top-level groups, never counts of steps or examples.
var exactSections = regexp.MustCompile(`(?i)(?:^|[[:space:]])(?:đúng|chính xác|exactly)\s+([1-9]|10)\s+(?:nhóm|phần|sections?|groups?)(?:[[:space:],.:!?]|$)`)

func editorialSchema(in contentInput) map[string]any {
	type schema = map[string]any
	const textType = "string"
	str := schema{schemaType: textType}
	describedText := func(hint string) schema { return schema{schemaType: textType, schemaDescription: hint} }
	choice := func(values []string) schema { return schema{schemaType: textType, schemaEnum: values} }
	object := func(fields schema) schema {
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		return schema{schemaType: "object", schemaProperties: fields, schemaRequired: keys}
	}
	array := func(item schema) schema { return schema{schemaType: "array", schemaItems: item} }
	// Give the model field-local guidance without imposing quotas on sparse or sourced copy.
	item := object(schema{
		fieldLabel:    describedText("A concrete self-contained idea. Preserve required values and units."),
		"description": describedText("Explain how, why or with which concrete result. Keep named examples, units and conditions. Omit only when the label is self-explanatory."),
		fieldQuote:    str, fieldOrigin: choice([]string{originSource, originUser, "ai"}),
	})
	// JSON may omit an explanation. Go still serializes a string for the Studio editor.
	item[schemaRequired] = []string{fieldLabel, fieldOrigin, fieldQuote}
	taxonomy := func(key string) schema {
		return choice(strings.Fields(designplanner.Vocabulary[key]))
	}
	section := object(schema{
		"relationship": schema{schemaType: textType, schemaEnum: relationships, schemaDescription: "Relation WITHIN the group only. Default independent. Use progression only for increasing levels, ordered for steps, paired for corresponding attributes, parts for components. Do not repeat the global relation by default."},
		"priority":     choice([]string{"high", "medium", "low"}),
		"heading":      describedText("Short distinct criterion, stage, period or topic. Avoid repeated synonyms."),
		"kind":         choice([]string{"definition", sectionList, sectionProcess, sectionComparison}),
		schemaItems:    array(item),
	})
	sections := array(section)
	sections[schemaDescription] = "At most 10 groups."

	groups, perGroup := in.requestedCounts()
	if !in.SourceOnly {
		// Generate the label before its optional elaboration.
		item["propertyOrdering"] = []string{fieldLabel, fieldOrigin, fieldQuote, "description"}
	}
	if groups > 0 {
		sections["minItems"], sections["maxItems"] = groups, groups
		items := section[schemaProperties].(schema)[schemaItems].(schema)
		if perGroup > 0 {
			items["minItems"], items["maxItems"] = perGroup, perGroup
		}
	}
	fields := item[schemaProperties].(schema)
	if in.Source == "" {
		fields[fieldOrigin].(schema)[schemaEnum] = []string{"ai", originUser}
		fields[fieldQuote] = describedText("Empty string for AI facts. For user evidence only, copy exact text from prompt, never translated.")
	} else if in.SourceOnly {
		fields[fieldOrigin].(schema)[schemaEnum] = []string{originSource}
	}
	result := object(schema{
		"structure": taxonomy("structure"), "domain": taxonomy("domain"), "reader": taxonomy(fieldAudience), "purpose": taxonomy("purpose"),
		fieldTitle:    describedText("Short subject title without a slogan or question."),
		"subtitle":    describedText("One direct definition or takeaway in about 12 words. Leave empty if it repeats the title."),
		fieldGoal:     describedText("The reader outcome in one sentence."),
		fieldAudience: str,
		fieldSections: sections,
		"missing":     array(str),
	})
	result["propertyOrdering"] = []string{fieldTitle, fieldAudience, fieldGoal, "structure", "subtitle", fieldSections, "missing", "domain", "reader", "purpose"}
	return result
}

func fits(s string, n int) bool {
	return s == "" || (promptpipeline.ValidSource(s) && utf8.RuneCountInString(s) <= n)
}

func (in contentInput) valid() bool {
	return fits(in.Audience, 240) && fits(in.Goal, 400) && slices.Contains([]string{"", detailBrief, "standard", "detailed"}, in.Detail) &&
		slices.Contains([]string{"", "1:1", "16:9", "9:16", "4:3", "3:4", "3:2", aspectTwoThree, aspectCinema}, in.Aspect) &&
		(in.Source == "" || promptpipeline.ValidSource(in.Source)) &&
		(in.Prompt == "" || promptpipeline.ValidSource(in.Prompt)) &&
		(in.Language == "vi" || in.Language == "en") &&
		(in.Source != "" || in.Prompt != "" && !in.SourceOnly) &&
		utf8.RuneCountInString(in.Prompt) <= layouts.MaxPromptChars
}

func (d contentDraft) valid(in contentInput, final bool) bool {

	if d.Intent != nil && !d.Intent.Valid() {
		return false
	}
	if d.Sections == nil || d.Missing == nil || len(d.Sections) > 10 || len(d.Missing) > 12 ||
		final && strings.TrimSpace(d.Title) == "" || !in.printable(d.Title, 160) || !in.printable(d.Subtitle, 240) ||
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
		if count > 48 || s.Items == nil || !slices.Contains(sectionKinds, s.Kind) || !fits(s.Visual, 400) || !in.printable(s.Heading, 120) {
			return false
		}
		for _, i := range s.Items {
			if !i.valid(in, final, s.Excluded) {
				return false
			}
		}
	}
	return true
}

func (i contentItem) valid(in contentInput, final, sectionExcluded bool) bool {
	if !in.printable(i.Label, 160) || !in.printable(i.Description, 320) || !fits(i.Quote, 1000) || final && !sectionExcluded && !i.Excluded && strings.TrimSpace(i.Label) == "" {
		return false
	}
	if !final && i.Label == "" && i.Description == "" && i.Quote == "" && i.Origin == originSource {
		return true
	}
	if in.SourceOnly && (i.Origin != originSource || !strings.Contains(i.Quote, i.Label) || !strings.Contains(i.Quote, i.Description)) {
		return false
	}
	switch i.Origin {
	case originSource:
		if strings.TrimSpace(i.Quote) == "" || !strings.Contains(in.Source, i.Quote) {
			return false
		}
	case originUser:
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
	return true
}

func (in contentInput) printable(s string, n int) bool {
	return fits(s, n) && (!in.SourceOnly || strings.Contains(in.Source, s))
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
		fieldAudience: in.Audience, fieldGoal: in.Goal, fieldPrompt: in.Prompt, fieldSource: in.Source, "sourceOnly": in.SourceOnly, "language": in.Language, "detail": in.Detail, "suggestedCharacters": in.suggestedCopy(),
	})
	if err != nil {
		return "", err
	}
	config := map[string]any{"responseMimeType": mimeJSON, "responseJsonSchema": schema, maxOutputTokensKey: 8192}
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
	text, origin := in.Prompt, originUser
	if in.Source != "" {
		text, origin = in.Source, originSource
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
	return contentDraft{Audience: in.Audience, Goal: in.Goal, Title: title, Sections: []contentSection{{Kind: sectionList, Items: items}}, Missing: []string{}}
}
