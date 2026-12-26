package images

import (
	"fmt"
	"regexp"
	"strconv"

	"infocraft.local/api/internal/promptpipeline/references"
)

var twoItems = regexp.MustCompile(`(?i)(?:^|[[:space:]])(?:hai|2|two) (?:ý|items|points)(?:[[:space:],.?!]|$)`)
var shortWorkflow = regexp.MustCompile(`(?i)(chữ ngắn|ngắn gọn|keep (it|text) short)`)
var perGroup = regexp.MustCompile(`(?i)(?:mỗi (?:nhóm|phần)|(?:per|each) (?:group|section))`)
var actionResult = regexp.MustCompile(`(?i)(?:hành động và (?:sản phẩm đầu ra|kết quả)|action and (?:deliverable|output))`)

// Only an explicit user constraint can fix the number of sections.
func (in contentInput) requestedCounts() (groups, items int) {
	if in.SourceOnly {
		return 0, 0
	}
	if matches := exactSections.FindAllStringSubmatch(in.Prompt, 2); len(matches) == 1 {
		groups, _ = strconv.Atoi(matches[0][1])
		if in.Source == "" && twoItems.MatchString(in.Prompt) && (perGroup.MatchString(in.Prompt) || actionResult.MatchString(in.Prompt)) {
			items = 2
		}
	}
	return groups, items
}

func (in contentInput) editorialSystem() string {
	return references.ContentPrinciples() + "\n" + editorialInstructions + "\n" + in.pageBudget()
}

func (in contentInput) pageBudget() string {
	budget := in.suggestedCopy()
	if budget.Low == 0 && !in.SourceOnly && in.Source == "" {
		return fmt.Sprintf("Brevity takes priority over standard and detailed guidance. Aim for at most %d visible characters across the page. Put each key fact in a standalone label. Normally leave description empty. Preserve required actions, results, conditions and units even if longer.", budget.High)
	}
	if budget.Low == 0 {
		return ""
	}
	return fmt.Sprintf("Plan the visible page around %d–%d characters in total, including title, headings and labels. Spend most of the space on explanations of core ideas. Use concise examples, not introductory phrases. Omit repeated prose. This is a guide, not a quota.", budget.Low, budget.High)
}
