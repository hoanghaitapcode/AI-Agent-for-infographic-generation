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
var twoItems = regexp.MustCompile(`(?i)(?:^|[[:space:]])(?:hai|2|two) (?:ý|items|points)(?:[[:space:],.?!]|$)`)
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
		return editorialFocus{outline: "Use one row per distinct criterion with the same alternatives in the same order. Prefer three concise rows for a general comparison. Include a worked example of one situation as a criterion. Distinguish roles, inputs and results.", label: "Name of one alternative, identical across criteria.", detail: "One distinct difference in at most 8 words. Use parallel wording across alternatives. No repeated criterion."}
	case in.overviewType() == "overview":
		return editorialFocus{outline: "Define the field once in the subtitle. Include actual course names (not adjacent disciplines), hands-on skills, a concrete student project and distinct job options. Treat these groups as independent, not a hierarchy or career ladder.", label: "A standalone subject, practical deliverable or distinct job title. For projects name what a student can build."}
	case learningPeriods.MatchString(q) && in.Detail != "detailed" && !strings.ContainsAny(q, ".,:;?!") && len(regexpPeriods.FindAllString(q, -1)) == 1 && !scopeOverride.MatchString(q):
		n, _ := strconv.Atoi(learningPeriods.FindStringSubmatch(q)[1])
		return editorialFocus{n, 1, 1, "One group per week or month in chronological order. Heading identifies the period and focus. Each period ends in a different tangible output a learner can demonstrate.", "One hands-on action in 3–6 words without repeating the period or heading.", "Name the visible artifact in 3–6 words. No introductory phrase."}
	}
	return editorialFocus{}
}

var regexpPeriods = regexp.MustCompile(`(?i)[0-9]+[ -](?:tháng|tuần|months?|weeks?)`)
var scopeOverride = regexp.MustCompile(`(?i)(?:\d+|hai|ba|bốn|năm|sáu|two|three|four|five|six)[ -](?:giai đoạn|chặng|nhóm|phần|bước|stages?|groups?|sections?|phases?|steps?|ý|ví dụ|dự án|examples?|projects?|items?)|(?:^| )(?:chia|gộp|chỉ|theo|only|split|từng|every|per|by|mỗi|riêng|nhưng|lương|nên|có|cần|và|so sánh|là|làm|với|tại|gồm|bao gồm|including|include|without|không|trong đó)(?: |$)`)

func (in contentInput) editorialSystem() string {
	s := editorialInstructions + selectionHints
	if in.SourceOnly {
		return s + "\nSource only. Use only exact supplied excerpts for all printed fields. No outside examples."
	}
	if regexpPeriods.MatchString(in.Prompt) {
		s += "\nA requested study period is a learning schedule, not the duration of a physical process. Do not stretch a single task to fill the schedule. If needed, use repeated practice, observations, comparisons and improvements as separate milestones."
	}
	if in.Language == "vi" {
		s += "\n" + vietnameseEditing
	}
	if strings.Contains(strings.ToLower(in.Prompt), "vòng đời") || strings.Contains(strings.ToLower(in.Prompt), "life cycle") {
		s += "\nFor a life cycle, state how the final stage produces the first directly in the visible copy. Distinguish life stages from their coverings. Do not invent a connection for a non-repeating process."
	}
	if outline := in.focus().outline; outline != "" {
		s += "\nSpecific outline for this brief: " + outline
	}
	return s
}

const vietnameseEditing = `Dùng tiếng Việt tự nhiên, dễ quét mắt. Chỉ dẫn riêng của người dùng và bằng chứng được ưu tiên.
- Phụ đề trả lời ngay câu hỏi chính trong khoảng 12 từ, hoặc để trống. Tránh khẩu hiệu và lời hứa tuyệt đối. Tiêu đề nhóm 2–5 từ.
- Nhãn nêu một việc cụ thể. Ví dụ “Gỡ lỗi” thay cho “Gỡ lỗi và sửa lỗi hệ thống”. Mô tả bổ sung một ví dụ hoặc kết quả khác nhãn, khoảng 6–9 từ. Giữ đủ dữ kiện, đơn vị và điều kiện đi kèm.
- Kiểm tra nghĩa chuyên ngành. Ví dụ, precipitation trong khí tượng là giáng thủy, trong hóa học là kết tủa. Mô tả chu trình tự nhiên bằng hiện tượng quan sát được. Phân biệt báo cáo tổng hợp với phiếu lỗi, bộ phận xử lý với nơi lưu trữ.
- Trình bày lộ trình nghề nghiệp như một ví dụ. Không xếp các nghề ngang hàng thành lộ trình. Nêu công cụ kèm công dụng. Không lặp cấp bậc bằng hai ngôn ngữ.
- Không vẽ biểu đồ định lượng nếu thiếu số liệu. Chỉ dùng mũi tên cho quan hệ có thật.`
