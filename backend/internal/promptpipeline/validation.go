package promptpipeline

import (
	"regexp"
	"strings"
)

var (
	sectionID    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
	number       = regexp.MustCompile(`[-+−]?\p{Nd}+(?:[.,]\p{Nd}+)*(?:[ \t]*[%‰])?`)
	noText       = regexp.MustCompile(`(?i)(?:\b(?:no|without|omit|remove|exclude|do not (?:include|add)|don't (?:include|add)) (?:any |all )?(?:visible |on-image )?(?:text|words|lettering|typography)\b|\b(?:text[- ]free|wordless)\b|(?:không|đừng) (?:có |dùng |hiển thị |thêm |viết |chứa |cần |sử dụng )?(?:bất kỳ )?(?:chữ|văn bản|chữ viết|nội dung chữ))`)
	inVietnamese = regexp.MustCompile(`(?i)(?:\bin vietnamese\b|\buse vietnamese\b|(?:bằng|dùng|sang|viết|là) tiếng việt)`)
	inEnglish    = regexp.MustCompile(`(?i)(?:\bin english\b|\buse english\b|(?:bằng|dùng|sang|viết|là) tiếng anh)`)
)

func requestedLanguage(in Input) string {
	if in.OutputLanguage != "" {
		return in.OutputLanguage
	}
	vi, en := inVietnamese.MatchString(in.Prompt), inEnglish.MatchString(in.Prompt)
	// When both languages are discussed, let the analyzer infer intent.
	switch {
	case vi && !en:
		return "vi"
	case en && !vi:
		return "en"
	default:
		return ""
	}
}

func cleanList(items []string, count, width int) bool {
	if items == nil || len(items) > count {
		return false
	}
	for _, s := range items {
		if !cleanText(s, width) {
			return false
		}
	}
	return true
}

func validCopy(s Section, mode string) bool {
	if s.Heading != "" && !cleanText(s.Heading, 240) || !cleanList(s.TextLabels, 16, 500) || !cleanList(s.Dialogues, 12, 500) {
		return false
	}
	switch mode {
	case textModeNone:
		return s.Heading == "" && len(s.TextLabels)+len(s.Dialogues) == 0
	case textModeMinimal:
		return (s.Heading == "" || cleanText(s.Heading, 100)) && cleanList(s.TextLabels, 3, 100) && len(s.Dialogues) == 0
	case textModeStandard:
		return s.Heading != "" || len(s.TextLabels)+len(s.Dialogues) > 0
	}
	return false
}

func numericLiterals(s string) map[string]bool {
	values := make(map[string]bool)
	for _, n := range number.FindAllString(s, -1) {
		values[n] = true
	}
	return values
}

// The model is untrusted. These checks establish literal provenance, not
// semantic correctness (the source's groups, units and context still matter).
func validateContent(in Input, d Design) error {
	a, c := d.Analysis, d.StructuredContent
	if !cleanText(a.Topic, 300) || !cleanText(a.ContentType, 80) || !cleanText(a.Audience, 300) ||
		(a.Complexity != "low" && a.Complexity != "medium" && a.Complexity != "high") ||
		!languageCode.MatchString(a.SourceLanguage) || !languageCode.MatchString(a.OutputLanguage) ||
		c.Language != a.OutputLanguage || !cleanList(a.LearningObjectives, 3, 500) || len(a.LearningObjectives) == 0 ||
		!cleanList(a.PreservedFacts, 128, 1500) || len(c.Sections) == 0 || len(c.Sections) > 24 {
		return ErrInvalidDesign
	}
	if lang := requestedLanguage(in); lang != "" && !strings.EqualFold(c.Language, lang) {
		return ErrInvalidDesign
	}
	if (c.TextMode == textModeNone) != noText.MatchString(in.Prompt) ||
		(c.TextMode == textModeNone && c.Title != "") || (c.TextMode != textModeNone && !cleanText(c.Title, 240)) {
		return ErrInvalidDesign
	}

	// Separate explicit design numbers (e.g. 16:9) from source quantities.
	source := in.Prompt
	if c.DesignInstructions != nil && !cleanList(c.DesignInstructions, 12, 500) {
		return ErrInvalidDesign
	}
	for _, instruction := range c.DesignInstructions {
		if !strings.Contains(in.Prompt, instruction) {
			return ErrInvalidDesign
		}
		source = strings.Replace(source, instruction, " ", 1)
	}
	facts := make(map[string]bool)
	for _, fact := range a.PreservedFacts {
		if facts[fact] || !strings.Contains(in.Prompt, fact) {
			return ErrInvalidDesign
		}
		facts[fact] = true
	}

	if err := validateSections(c, facts); err != nil {
		return err
	}
	retained := numericLiterals(strings.Join(a.PreservedFacts, "\n"))
	for n := range numericLiterals(source) {
		if !retained[n] {
			return ErrInvalidDesign
		}
	}
	originals := numericLiterals(in.Prompt)
	for n := range retained {
		if !originals[n] {
			return ErrInvalidDesign
		}
	}
	for n := range numericLiterals(c.Title) {
		if !retained[n] {
			return ErrInvalidDesign
		}
	}
	return nil
}

func validateSections(c StructuredContent, facts map[string]bool) error {
	ids, covered := make(map[string]bool), make(map[string]bool)
	for _, s := range c.Sections {
		if !sectionID.MatchString(s.ID) || credentialPattern.MatchString(s.ID) || ids[s.ID] || !cleanText(s.Content, 10000) ||
			!cleanText(s.VisualDescription, 1500) || !validCopy(s, c.TextMode) || !cleanList(s.PreservedFacts, 128, 1500) {
			return ErrInvalidDesign
		}
		ids[s.ID] = true
		for _, fact := range s.PreservedFacts {
			if !facts[fact] {
				return ErrInvalidDesign
			}
			covered[fact] = true
		}
		copyFields := []string{s.Heading, s.Content}
		copyFields = append(copyFields, s.TextLabels...)
		copyFields = append(copyFields, s.Dialogues...)
		local := numericLiterals(strings.Join(s.PreservedFacts, "\n"))
		for n := range numericLiterals(strings.Join(copyFields, "\n")) {
			if !local[n] {
				return ErrInvalidDesign
			}
		}
	}
	if len(covered) != len(facts) {
		return ErrInvalidDesign
	}
	return nil
}
