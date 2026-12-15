package images

import "strings"

// Content relationships are independent of the recommended visual layout.
// Keep the order stable for the Gemini system instruction.
var contentKinds = []struct{ code, vi, en string }{
	{"sequence", "Quy trình gồm các bước tuần tự", "Step-by-step process"},
	{"chronology", "Các sự kiện theo thời gian", "Chronological events"},
	{"contrast", "So sánh hai đối tượng", "Comparison of two subjects"},
	{"tradeoffs", "Phân tích ưu và nhược điểm", "Pros and cons"},
	{"transformation", "Sự thay đổi trước và sau", "Before and after a change"},
	{"matrix", "So sánh theo nhiều tiêu chí", "Multi-criteria comparison"},
	{"central", "Chủ đề chính và các ý liên quan", "Central topic and related ideas"},
	{"overview", "Tổng hợp các ý độc lập", "Overview of independent items"},
	{"cycle", "Quá trình lặp lại", "Recurring cycle"},
	{"journey", "Hành trình qua các chặng mục tiêu", "Journey through milestones toward a goal"},
	{"metrics", "Tổng hợp chỉ số và số liệu", "Performance metrics and statistics"},
	{"hierarchy", "Các cấp bậc theo thứ tự", "Ranked levels"},
	{"proximity", "Các mức độ gần gũi hoặc ảnh hưởng", "Degrees of proximity or influence"},
	{"taxonomy", "Phân loại theo nhóm và nhánh", "Categories and subcategories"},
	{"parts", "Các bộ phận và cách lắp ghép", "Components and assembly"},
	{"interior", "Cấu tạo và các lớp bên trong", "Internal structure and layers"},
	{"hidden", "Biểu hiện và yếu tố ẩn", "Visible and hidden factors"},
	{"gap", "Khoảng cách giữa hiện trạng và mục tiêu", "Gap between current and desired states"},
	{"filter", "Các giai đoạn sàng lọc", "Successive filtering stages"},
	{"spatial", "Vị trí và quan hệ không gian", "Spatial relationships"},
	{"catalog", "Danh mục tra cứu theo nhóm", "Categorized collection"},
	{"scenes", "Câu chuyện qua từng cảnh", "Story told in scenes"},
	{"arc", "Diễn biến, cao trào và kết thúc", "Narrative tension, climax and resolution"},
	{"fit", "Các thành phần bổ trợ lẫn nhau", "Interdependent components"},
	{"overlap", "Phần chung và phần riêng giữa các nhóm", "Overlapping groups"},
	{"reference", "Tài liệu tra cứu nhiều thông tin chi tiết", "Detailed reference guide"},
}

// A malformed kind should not discard an otherwise usable recommendation.
func localizedKind(code, locale string) (string, bool) {
	code = strings.ToLower(strings.TrimSpace(code))
	for _, kind := range contentKinds {
		if kind.code == code || strings.EqualFold(kind.en, code) || strings.EqualFold(kind.vi, code) {
			if locale == "vi" {
				return kind.vi, true
			}
			return kind.en, true
		}
	}
	if locale == "vi" {
		return "Tổng quan nội dung", false
	}
	return "Content overview", false
}
