package images

import (
	"fmt"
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
var cycleBrief = regexp.MustCompile(`(?i)(?:vòng tuần hoàn|chu trình|vòng đời|life cycle|water cycle)`)
var systemBrief = regexp.MustCompile(`(?i)(?:thành phần|components|modules).*(?:phối hợp|tương tác|interact|together|flow)`)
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
			return editorialFocus{n, 2, 2, "One group per stage. Two items, the actual action then its deliverable. Name a precise artifact and keep the terminology consistent with its description. For software distinguish source files, compiled binaries, tests and running services. A source file is never the definition of an executable.", "Write a standalone action with object or a specific artifact in 3–7 words.", "A complete action or named artifact needs no explanation. Prefer an empty string. Add a qualifier only for clarity or required details."}
		}
		return editorialFocus{groups: n, outline: "One group per requested section, in order. For workflows distinguish the action from the deliverable. Use detail to explain how an action produces its result."}
	}
	if in.Detail == "brief" || in.Source != "" {
		return editorialFocus{}
	}
	q := strings.ToLower(strings.Join(strings.Fields(in.Prompt), " "))
	switch {
	case in.overviewType() == "career_overview":
		return editorialFocus{groups: 5,
			outline: "Define the role by its real output in the subtitle. Five groups in order: responsibilities, skills, tools, workplaces and one possible career path. Allocate about half the page to tasks and applied skills. Show named tools with uses. List employers and stages as short names. Include intermediate career levels between entry and leadership.",
			label:   "A specific task, skill, named tool, employer type or stage. Vary the item count with the importance of each group.",
			detail:  "Task or skill: concrete output or example. Tool: short use. Workplace and stage: usually empty."}
	case cycleBrief.MatchString(q):
		return editorialFocus{outline: "Explain the complete cycle to the stated audience. Each transition should answer what changes and why. Include a practical consequence if useful. Connect the end back to the start in the visible copy.", label: "Name the stage or consequence in natural language.", detail: "Describe cause and effect in a short sentence. Explain the mechanism, not just a synonym for the stage."}
	case systemBrief.MatchString(q):
		return editorialFocus{outline: "Name the components, including the service coordinating the work. In a separate ordered flow, trace the event across those same components from input to outcome.", label: "Name a component or concrete action.", detail: "Name the actor and what it sends, receives, checks or changes. Distinguish storage, processing and external services."}
	case comparisonBrief.MatchString(q):
		return editorialFocus{outline: "Use one row per distinct criterion with the same alternatives in the same order. Cover responsibilities, inputs or data, and named technologies for technical comparisons. Use concrete examples in place of generic synonyms. Include a worked example of one situation as a criterion. Distinguish roles, inputs and results. Check the direction of each interaction. State who initiates a request, who receives it and what comes back. Separate a request to a service from its query to a data store.", label: "Name of one alternative, identical across criteria.", detail: "Show what this alternative does under this criterion. Use active verbs with an explicit sender and recipient for data transfers. In the example use exactly the same event across alternatives and explain their interaction."}
	case in.overviewType() == "overview":
		return editorialFocus{outline: "Define the field once in the subtitle. Include actual course names (not adjacent disciplines), hands-on skills, a concrete student project and distinct job options. Treat these groups as independent, not a hierarchy or career ladder.", label: "A specific subject, skill, project or occupation.", detail: "For subjects, explain what is learned. Demonstrate a skill or project by a concrete application or result. A familiar job title can stand alone."}
	case learningPeriods.MatchString(q) && in.Detail != "detailed" && !strings.ContainsAny(q, ".,:;?!") && len(regexpPeriods.FindAllString(q, -1)) == 1 && !scopeOverride.MatchString(q):
		n, _ := strconv.Atoi(learningPeriods.FindStringSubmatch(q)[1])
		return editorialFocus{groups: n, outline: "One group per week or month in chronological order. Each period combines hands-on practice with a different demonstrable outcome. In each period show the method AND a real example of what to build. Name its input or expected output.", label: "Specific action or skill beyond the heading.", detail: "Give a specific deliverable with a testable result in every period. Use a concrete example such as an actual small project, never just a topic or a claim of understanding. Build on prior knowledge."}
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
	return s + "\n" + in.detailGuidance() + "\n" + in.pageBudget()
}

// Keep both field-level and page-level guidance consistent. This affects the
// initial draft only, never approved copy or source excerpts.
func (in contentInput) detailGuidance() string {
	if in.SourceOnly || in.Source != "" {
		return "Retain exact wording where required, including qualifications and technical terms."
	}
	if in.Detail == "brief" || shortWorkflow.MatchString(in.Prompt) {
		return "Prefer short standalone facts. Add just a few words when needed to clarify a concrete action or result. Keep distinct required facts."
	}
	if in.Detail == "detailed" {
		return "Add a precise example, reason or checkable outcome for important ideas. Use a short sentence where the distinction needs one."
	}
	return "Use one informative phrase, typically 5–10 words. A concrete example or mechanism matters more than word count. Skip explanations for self-evident names. Keep all requested details."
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

const vietnameseEditing = `Dùng tiếng Việt tự nhiên, dễ quét mắt. Chỉ dẫn riêng của người dùng và bằng chứng được ưu tiên.
- Phụ đề trả lời ngay câu hỏi chính trong khoảng 12 từ, hoặc để trống. Tránh khẩu hiệu và lời hứa tuyệt đối. Tiêu đề nhóm 2–5 từ.
- Nhãn nêu một việc cụ thể. Với ý chính, mô tả bằng cụm từ bổ sung cách làm, kết quả hoặc ví dụ. Chẳng hạn nhãn “Kiểm thử” đi cùng “Phát hiện lỗi trước phát hành”, nhãn “Git” đi cùng “Theo dõi thay đổi mã”. Không lặp nhãn trong mô tả. Chỉ dùng ví dụ phù hợp chủ đề. Tên riêng, nơi làm việc và cấp bậc đã rõ có thể đứng riêng. Giữ đủ dữ kiện, đơn vị và điều kiện đi kèm.
- Kiểm tra nghĩa chuyên ngành. Ví dụ, precipitation trong khí tượng là giáng thủy, trong hóa học là kết tủa. Mô tả chu trình tự nhiên bằng hiện tượng quan sát được. Phân biệt báo cáo tổng hợp với phiếu lỗi, bộ phận xử lý với nơi lưu trữ.
- Trình bày lộ trình nghề nghiệp như một ví dụ. Không xếp các nghề ngang hàng thành lộ trình. Nêu công cụ kèm công dụng. Không lặp cấp bậc bằng hai ngôn ngữ.
- Diễn giải cần có giá trị riêng. Khi nói về một kỹ năng hoặc công nghệ, kèm tình huống ứng dụng. Khi nói về kế hoạch học, nêu sản phẩm cụ thể theo từng mốc. Trong quy trình kỹ thuật, kiểm tra xem mô tả có đúng với sản phẩm vừa đặt tên hay chưa. Phân biệt mã nguồn với tệp thực thi. Tránh dịch sát chữ gây sai nghĩa.
- Không vẽ biểu đồ định lượng nếu thiếu số liệu. Chỉ dùng mũi tên cho quan hệ có thật.`
