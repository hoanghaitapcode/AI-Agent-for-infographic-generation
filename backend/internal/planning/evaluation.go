package planning

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"
)

const contentVersion = "content-analysis-v2"
const evaluationInstruction = `
The brief contains prompt, overrides, locale, outputLanguage and sourceOnly. Resolve each field
independently: explicit overrides first, then prompt, then inference. Use outputLanguage as
the default language. Use overrides.mustKeepNotes as the ordered mandatory notes.
For every note put its zero-based index exactly once in mustKeepIndexes (optional array on a required unit whose evidence supports the note), or in unmetMustKeepNotes when unsupported.
` + evaluationFields + `
Even when clarifying include a literal source excerpt as a unit.
`
const evaluationFields = `Return evaluation with keys inputType (topic-only, source-based, ambiguous), decision
(proceed, enrich, clarify, source-only), reason (explanation in locale), missingAspects
(array of specific gaps), sourceOnly (boolean, true if requested in prompt or options),
brief (goal: summarize/communicate/guide, audience: short string, contentLanguage: vi/en),
origins (topic, mainMessage, goal, audience, contentLanguage each prompt or inferred).
Each origins value MUST be exactly "prompt" or "inferred", never the field's actual text.
Example: "origins":{"topic":"prompt","mainMessage":"inferred","goal":"inferred","audience":"inferred","contentLanguage":"inferred"}.
Return at least one unit quoting the supplied sourceText, even for a topic-only request.
Assess clarity, coverage, density, goal, audience, available facts and repetition by
meaning. Proceed with sufficiently concrete ideas, including three short steps. Enrich
a clear but sparse topic like Real Madrid: list missing aspects only, never add facts.
Respect requests for no additions in any language with source-only. Clarify ambiguous
topics like football or missing mandatory facts with a specific question as reason.
`

// ContentOptions configures Guided content analysis.
type ContentOptions struct {
	SourceID       *string          `json:"sourceId"`
	Version        string           `json:"version,omitempty"`
	Prompt         string           `json:"prompt"`
	Locale         string           `json:"locale"`
	OutputLanguage string           `json:"outputLanguage"`
	SourceOnly     bool             `json:"sourceOnly"`
	Overrides      ContentOverrides `json:"overrides"`
}
type ContentOverrides struct {
	TextMode         string          `json:"textMode,omitempty"`
	Topic            string          `json:"topic,omitempty"`
	MainMessage      string          `json:"mainMessage,omitempty"`
	Goal             string          `json:"goal,omitempty"`
	Audience         string          `json:"audience,omitempty"`
	ContentLanguage  string          `json:"contentLanguage,omitempty"`
	Detail           string          `json:"detail,omitempty"`
	DesiredPageCount json.RawMessage `json:"desiredPageCount,omitempty"`
	MustKeepNotes    []string        `json:"mustKeepNotes"`
}
type Evaluation struct {
	InputType      string            `json:"inputType"`
	Decision       string            `json:"decision"`
	Reason         string            `json:"reason"`
	MissingAspects []string          `json:"missingAspects"`
	SourceOnly     bool              `json:"sourceOnly"`
	Origins        map[string]string `json:"origins"`
	Brief          briefContent      `json:"brief"`
}

func validLanguage(s string) bool { return s == "vi" || s == "en" }
func validGoal(s string) bool     { return s == "summarize" || s == "communicate" || s == "guide" }
func (o ContentOptions) validate() error {
	v := o.Overrides
	if !slices.Contains([]string{"", "standard", "minimal", "none"}, v.TextMode) || !validLanguage(o.Locale) || !validLanguage(o.OutputLanguage) || utf8.RuneCountInString(o.Prompt) > 10_000 || strings.ContainsRune(o.Prompt, 0) ||
		v.ContentLanguage != "" && !validLanguage(v.ContentLanguage) || v.Goal != "" && !validGoal(v.Goal) ||
		v.Detail != "" && v.Detail != "standard" && v.Detail != "concise" || len(v.MustKeepNotes) > 10 ||
		v.Audience != "" && !validBriefText(strings.TrimSpace(v.Audience)) ||
		utf8.RuneCountInString(v.Topic) > 200 || utf8.RuneCountInString(v.MainMessage) > 500 ||
		strings.ContainsRune(v.Topic+v.MainMessage, 0) ||
		len(v.DesiredPageCount) > 0 && !slices.Contains([]string{`"auto"`, "1", "2", "3", "4", "5"}, string(v.DesiredPageCount)) {
		return invalidRequest("Invalid content options.")
	}
	for _, n := range v.MustKeepNotes {
		if !validBriefText(strings.TrimSpace(n)) {
			return invalidRequest("Invalid mandatory note.")
		}
	}
	return nil
}

func restricted(o *ContentOptions) bool {
	p := strings.ToLower(o.Prompt)
	for _, s := range []string{"chỉ dùng", "chỉ sử dụng", "chỉ dựa", "không bổ sung", "không thêm", "source-only", "only use", "use only", "do not add"} {
		if strings.Contains(p, s) {
			return true
		}
	}
	return o.SourceOnly
}

func resolveEvaluation(o *ContentOptions, c *AnalysisContent) bool {
	e := c.Evaluation
	if e == nil || len(e.Origins) != 5 || e.MissingAspects == nil || len(e.MissingAspects) > 20 || strings.TrimSpace(e.Reason) == "" ||
		!slices.Contains([]string{"topic-only", "source-based", "ambiguous"}, e.InputType) ||
		!slices.Contains([]string{"clarify", "enrich", "proceed", "source-only"}, e.Decision) {
		return false
	}
	for _, gap := range e.MissingAspects {
		if !validBriefText(strings.TrimSpace(gap)) {
			return false
		}
	}
	v, b := o.Overrides, &e.Brief
	for _, f := range []struct {
		name, value string
		dst         *string
	}{
		{"topic", v.Topic, &c.Topic}, {"mainMessage", v.MainMessage, &c.MainMessage}, {"goal", v.Goal, &b.Goal},
		{"audience", v.Audience, &b.Audience}, {"contentLanguage", v.ContentLanguage, &b.ContentLanguage},
	} {
		if f.value != "" {
			*f.dst = strings.TrimSpace(f.value)
			e.Origins[f.name] = "override"
		} else if origin := e.Origins[f.name]; origin != "prompt" && origin != "inferred" {
			return false
		}
	}
	if e.Origins["contentLanguage"] == "inferred" {
		b.ContentLanguage = o.OutputLanguage
	}
	if !validGoal(b.Goal) || !validLanguage(b.ContentLanguage) || !validBriefText(strings.TrimSpace(b.Audience)) {
		return false
	}
	b.Detail = v.Detail
	if b.Detail == "" {
		b.Detail = "standard"
	}
	b.DesiredPageCount = v.DesiredPageCount
	if len(b.DesiredPageCount) == 0 {
		b.DesiredPageCount = json.RawMessage(`"auto"`)
	}
	b.MustKeepNotes = append([]string{}, v.MustKeepNotes...)
	e.SourceOnly = e.SourceOnly || restricted(o) || e.Decision == "source-only"
	switch {
	case len(c.UnmetMustKeepNotes) > 0:
		e.Decision = "clarify"
		e.Reason = "Bạn có thể cung cấp nguồn cho các ý bắt buộc còn thiếu không?"
		if o.Locale == "en" {
			e.Reason = "Can you provide evidence for the missing required points?"
		}
	case e.InputType == "ambiguous" || e.Decision == "clarify":
		return e.Decision == "clarify" && strings.Contains(e.Reason, "?")
	case e.SourceOnly && e.Decision != "source-only":
		e.Decision = "source-only"
		e.Reason = "Chỉ sử dụng thông tin đã cung cấp."
		if o.Locale == "en" {
			e.Reason = "Use only the supplied information."
		}
	case e.Decision == "enrich" && len(e.MissingAspects) == 0:
		return false
	}
	return true
}

func mockEvaluation(input AnalysisInput, c *AnalysisContent) *Evaluation {
	o := input.Content
	e := &Evaluation{InputType: "topic-only", Decision: "enrich", Reason: "Chủ đề rõ nhưng thiếu nội dung minh họa.", MissingAspects: []string{"Đặc điểm nổi bật"},
		Origins: map[string]string{"topic": "prompt", "mainMessage": "inferred", "audience": "inferred", "goal": "inferred", "contentLanguage": "inferred"},
		Brief:   briefContent{Goal: "communicate", Audience: "Độc giả phổ thông", ContentLanguage: o.OutputLanguage}}
	text := strings.ToLower(strings.TrimSpace(o.Prompt))
	if strings.Contains(text, "học sinh") {
		e.Brief.Audience = "Học sinh"
		e.Origins["audience"] = "prompt"
	}
	if strings.Contains(text, "hướng dẫn") || strings.Contains(text, "bước 1") {
		e.Brief.Goal = "guide"
		e.Origins["goal"] = "prompt"
	}
	if strings.Contains(text, "tóm tắt") {
		e.Brief.Goal = "summarize"
		e.Origins["goal"] = "prompt"
	}
	distinct := map[string]bool{}
	for _, u := range c.Units {
		distinct[strings.Trim(strings.ToLower(u.Text), " .!?")] = true
	}
	switch {
	case (text == "bóng đá" || text == "football") && o.Overrides.Topic == "" && o.Overrides.Goal == "":
		e.InputType, e.Decision, e.Reason = "ambiguous", "clarify", "Bạn muốn trình bày khía cạnh nào của bóng đá?"
	case len(distinct) >= 3 || strings.Contains(text, "bước 1") && strings.Contains(text, "bước 2") && strings.Contains(text, "bước 3"):
		e.InputType, e.Decision, e.Reason, e.MissingAspects = "source-based", "proceed", "Các ý đã đủ cụ thể.", []string{}
	}
	return e
}
