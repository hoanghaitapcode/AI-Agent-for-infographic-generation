package images

import (
	"regexp"
	"strconv"
	"strings"
)

// Only specialize unqualified role names. Longer requests and any supplied
// evidence must remain free to define their own scope and grouping.
var roleTitles = func() map[string]bool {
	roles := map[string]bool{}
	for _, name := range strings.Split(
		"software engineer|software developer|web developer|frontend developer|backend developer|full stack developer|data engineer|data scientist|data analyst|business analyst|graphic designer|product designer|ux designer|ui designer|mechanical engineer|civil engineer|electrical engineer|"+
			"engineer|developer|designer|accountant|architect|nurse|teacher|pharmacist|chef|photographer|journalist|dentist|veterinarian|"+
			"kỹ sư|kỹ sư phần mềm|kỹ sư xây dựng|kỹ sư điện|kỹ sư cơ khí|kỹ sư dữ liệu|lập trình viên|lập trình viên web|nhà thiết kế đồ họa|nhà thiết kế nội thất|chuyên viên phân tích dữ liệu|giáo viên|bác sĩ|điều dưỡng|kế toán|kiến trúc sư|dược sĩ|đầu bếp|nhiếp ảnh gia", "|") {
		roles[name] = true
	}
	return roles
}()

func roleOverview(q string) bool {
	for _, prefix := range []string{"infographic about ", "infographic ", "nghề ", "giới thiệu nghề "} {
		if title, ok := strings.CutPrefix(q, prefix); ok {
			q = title
			break
		}
	}
	return roleTitles[strings.TrimSuffix(q, " infographic")]
}

// Specialize only clear requests. A reference, an explicit outline or a
// focused question takes precedence over defaults for a whole subject.
var twoItems = regexp.MustCompile(`(?i)(?:hai|2|two) (?:ý|items|points)`)
var shortWorkflow = regexp.MustCompile(`(?i)(chữ ngắn|ngắn gọn|keep (it|text) short)`)
var actionResult = regexp.MustCompile(`(?i)(?:hành động và (?:sản phẩm đầu ra|kết quả)|action and (?:deliverable|output))`)
var learningPeriods = regexp.MustCompile(`(?i)^(?:lộ trình học|kế hoạch học|learning plan|roadmap to learn) .{0,80}?\b([2-6])[ -](?:tháng|tuần|months?|weeks?)(?: |$)`)
var comparisonBrief = regexp.MustCompile(`(?i)^(?:so sánh |compare ).+(?: và | với | and | vs\.? ).+`)
var programBrief = regexp.MustCompile(`(?i)^ngành [\p{L} ]+$`)

type editorialFocus struct {
	groups, minItems, maxItems int
	outline, label, detail     string
}

func (in contentInput) overviewType() string {
	if in.SourceOnly || in.Source != "" || in.Detail == "brief" {
		return ""
	}
	q := strings.ToLower(strings.Join(strings.Fields(in.Prompt), " "))
	switch {
	case roleOverview(q):
		return "career_overview"
	case programBrief.MatchString(q) && len(strings.Fields(q)) <= 6 && !scopeOverride.MatchString(q):
		return "overview"
	}
	return ""
}

func (in contentInput) focus() editorialFocus {
	if in.SourceOnly {
		return editorialFocus{}
	}
	if matches := exactSections.FindAllStringSubmatch(in.Prompt, 2); len(matches) == 1 {
		n, _ := strconv.Atoi(matches[0][1])
		if in.Source == "" && shortWorkflow.MatchString(in.Prompt) && actionResult.MatchString(in.Prompt) && twoItems.MatchString(in.Prompt) {
			return editorialFocus{n, 2, 2, "One group per stage. Two standalone phrases: one concrete action then the specific deliverable.", "Name one actual action OR one resulting artifact. Avoid a generic category name.", ""}
		}
		return editorialFocus{groups: n, outline: "One group per requested section, in order. For workflows distinguish the action from the deliverable. Keep both labels self-contained and skip redundant descriptions."}
	}
	if in.Detail == "brief" || in.Source != "" {
		return editorialFocus{}
	}
	q := strings.ToLower(strings.Join(strings.Fields(in.Prompt), " "))
	switch {
	case in.overviewType() == "career_overview":
		return editorialFocus{5, 2, 3, "Five groups in order: daily tasks, practical skills, tools with uses, employer types, possible career progression. Use examples specific to this field. No additional definition group.", "One meaningful standalone phrase in 3–8 words. Include the tool and its use together. Use natural local terms for workplaces.", ""}
	case comparisonBrief.MatchString(q):
		return editorialFocus{outline: "Use one group per criterion with the same alternatives in the same order. Include a worked example of one situation as a criterion. Distinguish roles, inputs and results.", label: "Name of one alternative, identical across criteria.", detail: "Specific difference for this criterion. Use parallel wording across alternatives."}
	case in.overviewType() == "overview":
		return editorialFocus{outline: "Define the field once in the subtitle. Include actual course names (not adjacent disciplines), hands-on skills, a concrete student project and distinct job options. Treat these groups as independent, not a hierarchy or career ladder.", label: "A standalone subject, practical deliverable or distinct job title. For projects name what a student can build."}
	case learningPeriods.MatchString(q) && in.Detail != "detailed" && !strings.ContainsAny(q, ".,:;?!") && len(regexpPeriods.FindAllString(q, -1)) == 1 && !scopeOverride.MatchString(q):
		n, _ := strconv.Atoi(learningPeriods.FindStringSubmatch(q)[1])
		return editorialFocus{n, 1, 1, "One group per week or month in chronological order. Heading identifies the period and focus. Each period ends in a different tangible output a learner can demonstrate.", "A specific hands-on action.", "Concrete deliverable or observable test of success, in up to eight words."}
	}
	return editorialFocus{}
}

var regexpPeriods = regexp.MustCompile(`(?i)[0-9]+[ -](?:tháng|tuần|months?|weeks?)`)
var scopeOverride = regexp.MustCompile(`(?i)\d+[ -](?:giai đoạn|chặng|nhóm|phần|bước|stages?|groups?|sections?|phases?|steps?)|(?:^| )(?:chia|gộp|chỉ|theo|only|split|từng|every|per|by|mỗi|riêng|nhưng|lương|nên|có|cần|và|so sánh|là|làm|với|tại|gồm|bao gồm|including|include|without|không|trong đó)(?: |$)`)

func (in contentInput) editorialSystem() string {
	s := editorialInstructions + selectionHints
	if in.SourceOnly {
		return s + "\nSource only. Use only exact supplied excerpts for all printed fields. No outside examples."
	}
	if in.Language == "vi" {
		s += "\nBiên tập như một infographic tiếng Việt. Dùng thuật ngữ đúng chuyên ngành và tự nhiên, tránh dịch từng chữ. Phân biệt các từ đồng âm khác lĩnh vực (ví dụ precipitation trong khí tượng là giáng thủy, trong hóa học là kết tủa). Không xếp các nghề ngang hàng thành lộ trình thăng tiến. Tiêu đề ngắn, phụ đề tối đa một câu ngắn. Mỗi nhãn phải có ý nghĩa khi đọc riêng. Mô tả chỉ thêm kết quả hoặc ví dụ cụ thể, tối đa một cụm ngắn. Giữ nguyên các chi tiết bắt buộc và trích dẫn."
	}
	if outline := in.focus().outline; outline != "" {
		s += "\nSpecific outline for this brief: " + outline
	}
	return s
}
