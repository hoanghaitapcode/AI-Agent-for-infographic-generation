package images

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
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
	switch in.Aspect {
	case "2.35:1":
		return target * 7 / 10
	case "9:16", "2:3":
		return target * 9 / 10
	}
	return target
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

// Only specialize unqualified role names. Longer requests and any supplied
// evidence must remain free to define their own scope and grouping.
var roleTitle = regexp.MustCompile(`(?i)^(?:(?:infographic(?: about)?|nghề|giới thiệu nghề) )?(?:(?:(?:software|hardware|civil|mechanical|electrical|data|cloud|machine learning|ai|devops|web|mobile|front[ -]?end|back[ -]?end|full[ -]?stack|graphic|ux|ui|product|business|financial) )?(?:engineer|developer|designer|analyst|scientist)|accountant|architect|nurse|teacher|pharmacist|chef|photographer|journalist|dentist|veterinarian|kỹ sư(?: phần mềm|xây dựng|điện|cơ khí|dữ liệu)?|lập trình viên(?: web|di động)?|nhà thiết kế(?: đồ họa|nội thất)?|chuyên viên phân tích dữ liệu|giáo viên|bác sĩ|điều dưỡng|kế toán|kiến trúc sư|dược sĩ|đầu bếp|nhiếp ảnh gia)(?: infographic)?$`)

func (in contentInput) broadRole() bool {
	title := strings.Join(strings.Fields(in.Prompt), " ")
	return !in.SourceOnly && in.Source == "" && in.Detail != "brief" && roleTitle.MatchString(title)
}

// Specialize only clear requests. A reference, an explicit outline or a
// focused question takes precedence over defaults for a whole subject.
var learningPeriods = regexp.MustCompile(`(?i)^(?:lộ trình|kế hoạch|learning plan|roadmap) .{0,80}?\b([2-6])[ -](?:tháng|tuần|months?|weeks?)(?: |$)`)
var comparisonBrief = regexp.MustCompile(`(?i)^(?:so sánh |compare ).+(?: và | với | and | vs\.? ).+`)
var programBrief = regexp.MustCompile(`(?i)^ngành [\p{L} ]+$`)

type editorialFocus struct {
	groups, minItems, maxItems int
	outline, label, detail     string
}

func (in contentInput) focus() editorialFocus {
	if in.SourceOnly || in.Source != "" {
		return editorialFocus{}
	}
	if matches := exactSections.FindAllStringSubmatch(in.Prompt, 2); len(matches) == 1 {
		n, _ := strconv.Atoi(matches[0][1])
		return editorialFocus{groups: n, outline: "One group per requested section, in order. For workflows distinguish the action from the deliverable. Keep both labels self-contained and skip redundant descriptions."}
	}
	if in.Detail == "brief" {
		return editorialFocus{}
	}
	q := strings.Join(strings.Fields(in.Prompt), " ")
	switch {
	case in.broadRole():
		return editorialFocus{5, 2, 3, "Five groups in order: daily tasks, practical skills, tools with uses, employer types, possible career progression. Use examples specific to this field. No additional definition group.", "Short concrete example, action, tool, employer type or career stage.", "Empty except for a tool's use. Keep it under six words."}
	case comparisonBrief.MatchString(q):
		return editorialFocus{outline: "Use one group per criterion with the same alternatives in the same order. Include a worked example of one situation as a criterion. Distinguish roles, inputs and results.", label: "Name of one alternative, identical across criteria.", detail: "Specific difference for this criterion. Use parallel wording across alternatives."}
	case programBrief.MatchString(q):
		return editorialFocus{outline: "Define the field once in the subtitle. Cover subjects, applied skills with concrete projects, and specific job options. No repeated definition.", detail: "Empty for names. For projects name what a student can build."}
	case learningPeriods.MatchString(q) && !strings.ContainsAny(q, ".,:;?!") && len(regexpPeriods.FindAllString(q, -1)) == 1 && !scopeOverride.MatchString(q):
		n, _ := strconv.Atoi(learningPeriods.FindStringSubmatch(q)[1])
		return editorialFocus{n, 1, 2, "One group per week or month in chronological order. Heading identifies the period and focus. Each period ends in a different tangible output a learner can demonstrate.", "A specific hands-on action.", "Concrete deliverable or observable test of success, never a list of topics."}
	}
	return editorialFocus{}
}

var regexpPeriods = regexp.MustCompile(`(?i)[0-9]+[ -](?:tháng|tuần|months?|weeks?)`)
var scopeOverride = regexp.MustCompile(`(?i)\d+[ -](?:giai đoạn|chặng|nhóm|phần|bước|stages?|groups?|sections?|phases?|steps?)|(?:chia|gộp|chỉ|theo|only|split|từng|every|per|by|mỗi|riêng|nhưng) `)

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
		"description": schema{"type": "string", "description": "Empty for standalone labels. Otherwise add a concrete use, contrast or observable result. No paraphrase of the label."},
		"quote":       str, "origin": schema{"type": "string", "enum": []string{"source", "user", "ai"}},
	})
	intent := schema{}
	for key, values := range designplanner.Vocabulary {
		intent[key] = schema{"type": "string", "enum": strings.Fields(values)}
	}
	section := object(schema{
		"relationship": schema{"type": "string", "enum": relationships, "description": "Relation WITHIN the group only. Default independent. Use progression only for increasing levels, ordered for steps, paired for corresponding attributes, parts for components. Do not repeat the global relation by default."},
		"priority":     schema{"type": "string", "enum": []string{"high", "medium", "low"}}, "heading": str, "kind": schema{"type": "string", "enum": sectionKinds}, "visual": str, "items": array(item)})
	sections := array(section)
	sections["description"] = "One section per reader question, shared comparison criterion or requested period. Keep explicit deliverables. Preserve sparse evidence without padding. Use at most 10 groups."

	focus := in.focus()
	if focus.groups > 0 {
		sections["minItems"], sections["maxItems"] = focus.groups, focus.groups
		items := section["properties"].(schema)["items"].(schema)
		if focus.minItems > 0 {
			items["minItems"], items["maxItems"] = focus.minItems, focus.maxItems
		}
	} else if in.Source != "" && !in.SourceOnly {
		if matches := exactSections.FindAllStringSubmatch(in.Prompt, 2); len(matches) == 1 {
			n, _ := strconv.Atoi(matches[0][1])
			sections["minItems"], sections["maxItems"] = n, n
		}
	}
	if focus.outline != "" {
		sections["description"] = focus.outline
	}
	fields := item["properties"].(schema)
	if focus.label != "" {
		fields["label"].(schema)["description"] = focus.label
	}
	if focus.detail != "" {
		fields["description"].(schema)["description"] = focus.detail
	}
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
	return object(schema{"layoutCandidates": candidates(layoutIDs), "styleCandidates": candidates(styleIDs), "designIntent": object(intent), "title": schema{"type": "string", "description": "Short subject title without a slogan or question."}, "subtitle": schema{"type": "string", "description": "One specific takeaway or definition, otherwise empty. No introduction."}, "hero": str, "goal": schema{"type": "string", "description": "The practical question this page answers, including all required angles."}, "audience": str, "sections": sections, "missing": array(str)})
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
	input, err := json.Marshal(struct {
		contentInput
		Target int `json:"targetCharacters"`
	}{in, in.copyTarget()})
	if err != nil {
		return contentDraft{}, err
	}
	config := map[string]any{"responseMimeType": "application/json", "responseJsonSchema": editorialSchema(in), "maxOutputTokens": 8192}
	if g != nil && strings.HasPrefix(g.cfg.Model, "gemini-3.") {
		config["thinkingConfig"] = map[string]string{"thinkingLevel": "MEDIUM"}
	}
	raw, err := g.structuredJSON(ctx, editorialInstructions+selectionHints+"\nEditorial priority after catalog review: "+in.focus().outline+" Keep all required answers within the copy budget by shortening labels and omitting redundant descriptions. Use exact evidence only.", string(input), config)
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
