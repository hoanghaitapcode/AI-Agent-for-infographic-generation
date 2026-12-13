package layouts

import "strings"

type Variant struct {
	ID          string `json:"id"`
	VI          string `json:"vi"`
	EN          string `json:"en"`
	Instruction string `json:"instruction"`
	Focus       string `json:"-"`
}

type Option struct {
	Layout
	Variants []Variant `json:"variants,omitempty"`
}

// Keep explicit placement guidance short enough to survive the prompt limit.
var options = buildOptions()

func buildOptions() []Option {
	labels := map[string][2]string{
		"timeline":           {"Dòng thời gian", "Xếp các mốc theo thời gian trên một trục, ghi ngày cạnh từng sự kiện."},
		"process":            {"Các bước thực hiện", "Đánh số các bước, nối theo thứ tự bằng mũi tên, mỗi bước có biểu tượng hành động."},
		"before-after":       {"Trước và sau", "Chia đôi, bên trái là trước, bên phải là sau, dùng mũi tên thể hiện thay đổi."},
		"a-vs-b":             {"A và B", "Đặt A bên trái, B bên phải, căn các tiêu chí tương ứng cùng hàng."},
		"pro-con":            {"Ưu và nhược điểm", "Chia hai cột cân đối, ưu điểm bên trái, nhược điểm bên phải, dùng dấu cộng và trừ."},
		"pyramid":            {"Kim tự tháp", "Xếp các tầng thành kim tự tháp thẳng đứng, cấp cao nhất ở đỉnh."},
		"concentric":         {"Vòng đồng tâm", "Vẽ các vòng đồng tâm, từ lõi ra ngoài theo mức độ ảnh hưởng."},
		"exploded":           {"Tách rời bộ phận", "Tách các bộ phận ra quanh vật thể, nối nhãn và thể hiện vị trí lắp ghép."},
		"cross-section":      {"Mặt cắt", "Vẽ mặt cắt qua vật thể, ghi nhãn các lớp và thành phần bên trong."},
		"coordinate-labeled": {"Đánh dấu tọa độ", "Gắn mã tọa độ cho từng cụm, dùng thước và vạch trục để định vị."},
		"grid-cell":          {"Lưới ô cố định", "Chia cụm thành các ô chữ nhật căn thẳng, phân cách bằng nét đậm."},
		"free-flowing":       {"Bố cục tự do", "Sắp các cụm lớn nhỏ như trang tạp chí, dùng khung chấm và mũi tên liên kết."},
	}
	var result []Option
	for _, layout := range Catalog {
		option := Option{Layout: layout}
		for _, row := range strings.Split(sections[layout.ID]["Variants"], "\n") {
			cells := strings.Split(row, "|")
			if len(cells) != 5 || !strings.HasPrefix(strings.TrimSpace(cells[1]), "**") {
				continue
			}
			name := strings.Trim(cells[1], " *")
			id := strings.ReplaceAll(strings.ToLower(name), " ", "-")
			label, ok := labels[id]
			if !ok {
				panic("missing layout variant: " + id)
			}
			option.Variants = append(option.Variants, Variant{ID: id, VI: label[0], EN: name, Instruction: label[1], Focus: strings.TrimSpace(cells[2]) + " — " + strings.TrimSpace(cells[3])})
		}
		result = append(result, option)
	}
	return result
}

func Options() []Option { return options }

func FindVariant(layoutID, variantID string) (Variant, bool) {
	for _, option := range options {
		if option.ID != layoutID {
			continue
		}
		for _, variant := range option.Variants {
			if variant.ID == variantID {
				return variant, true
			}
		}
	}
	return Variant{}, false
}
