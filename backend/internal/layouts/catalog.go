// Package layouts defines prompt guidance shared by Studio and planning.
// Layout taxonomy: https://github.com/JimLiu/baoyu-skills/tree/main/skills/baoyu-infographic
package layouts

type Layout struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Instruction string `json:"instruction"`
}

var Catalog = []Layout{
	{"bento-grid", "Lưới thẻ", "Bento grid", "Chia nội dung thành các thẻ trên lưới, mỗi nhóm một thẻ, đọc từ trái sang phải rồi xuống dưới."},
	{"linear-progression", "Quy trình tuần tự", "Linear progression", "Xếp các bước theo thứ tự trên một trục, đánh số và nối các bước liên tiếp bằng mũi tên."},
	{"winding-roadmap", "Lộ trình", "Winding roadmap", "Đặt từng mốc theo thứ tự trên một đường uốn lượn, ghi nhãn ngay cạnh mốc."},
	{"binary-comparison", "So sánh hai bên", "Side-by-side comparison", "Chia hai cột cân đối, đặt mỗi đối tượng một bên và căn các tiêu chí tương ứng cùng hàng."},
	{"dashboard", "Bảng số liệu", "Dashboard", "Đặt các số liệu chính trong ô lớn kèm nhãn, đơn vị và ngữ cảnh gốc. Không tự suy ra tỷ lệ."},
	{"comparison-matrix", "Ma trận so sánh", "Comparison matrix", "Dùng bảng, mỗi cột một đối tượng, mỗi hàng một tiêu chí. Chỉ điền dữ liệu có trong nguồn."},
	{"hierarchical-layers", "Phân tầng", "Hierarchical layers", "Xếp các cấp thành tầng, cấp cao nhất ở trên, ghi nhãn từng tầng."},
	{"tree-branching", "Sơ đồ cây", "Branching tree", "Đặt chủ đề ở gốc, nối các nhánh con theo quan hệ phân loại."},
	{"hub-spoke", "Tỏa nhánh", "Hub and spoke", "Đặt chủ đề chính ở giữa, các ý liên quan bao quanh và nối vào tâm."},
	{"structural-breakdown", "Phân rã cấu trúc", "Structural breakdown", "Minh họa từng bộ phận của tổng thể bằng hình tách lớp và đường dẫn nhãn."},
	{"iceberg", "Tảng băng", "Iceberg", "Chia hình thành phần nổi và phần chìm để phân biệt biểu hiện và yếu tố ẩn."},
	{"bridge", "Cầu nối", "Bridge", "Đặt vấn đề và đích đến ở hai đầu, các bước giải quyết trên cầu nối."},
	{"funnel", "Phễu", "Funnel", "Xếp các giai đoạn lọc từ rộng đến hẹp, giữ đúng thứ tự và giá trị gốc."},
	{"isometric-map", "Bản đồ đẳng cự", "Isometric map", "Trình bày các khu vực theo phối cảnh đẳng cự, ghi nhãn cạnh từng khu vực."},
	{"periodic-table", "Bảng phân nhóm", "Periodic table", "Xếp các mục thành lưới ô đều, nhóm theo loại và dùng màu phân biệt nhóm."},
	{"comic-strip", "Khung truyện", "Comic strip", "Chia thành các khung truyện liên tiếp theo trình tự sự kiện, giữ lời dẫn ngắn gọn."},
	{"story-mountain", "Diễn biến câu chuyện", "Story mountain", "Sắp các sự kiện trên đường dốc tăng đến cao trào rồi hạ xuống kết thúc."},
	{"jigsaw", "Mảnh ghép", "Jigsaw", "Đặt mỗi thành phần trên một mảnh ghép, nối các phần thành tổng thể."},
	{"venn-diagram", "Biểu đồ Venn", "Venn diagram", "Dùng các vòng tròn giao nhau, đặt đặc điểm chung vào vùng giao và đặc điểm riêng ở ngoài vùng giao."},
	{"circular-flow", "Chu trình", "Circular flow", "Xếp các giai đoạn quanh vòng tròn, nối theo chiều mũi tên và quay về điểm đầu."},
	{"dense-modules", "Các nhóm chi tiết", "Dense modules", "Chia thành các cụm thông tin nhỏ có tiêu đề rõ, căn lưới và giữ khoảng cách dễ đọc."},
}

func ForFormat(format string) Layout {
	id := map[string]string{
		"list":       "bento-grid",
		"process":    "linear-progression",
		"timeline":   "winding-roadmap",
		"comparison": "binary-comparison",
		"statistics": "dashboard",
	}[format]
	for _, layout := range Catalog {
		if layout.ID == id {
			return layout
		}
	}
	return Layout{}
}
