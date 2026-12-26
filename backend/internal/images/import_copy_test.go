package images

import (
	"infocraft.local/api/internal/designplanner"
	"strings"
	"testing"
)

func TestLocalCopy(t *testing.T) {
	in := contentInput{Manual: true, SourceOnly: true, Prompt: "Đừng in yêu cầu này", Source: "# Số liệu\r\n## Lớp A\r\n- 30/40 bạn (75%)\r\n\r\nLớp B:\n• 18/20 bạn (90%)", Language: "vi"}
	d := importCopy(in)
	if !d.valid(in, true) || d.Title != "Số liệu" || len(d.Sections) != 2 || d.Sections[1].Items[0].Label != "18/20 bạn (90%)" {
		t.Fatal(d)
	}
	in.Source = "Các bước\n1. Lấy dữ liệu\n2. Kiểm tra\n3. Báo cáo"
	d = importCopy(in)
	_, plan := (contentSnapshot{Input: in, Draft: d}).planInput("16:9")
	if designplanner.Analyze(plan).Structure != "sequence" || d.Sections[0].Items[1].Label != "2. Kiểm tra" {
		t.Fatal(d)
	}
	in.Source = strings.TrimSpace(strings.Repeat("Dữ liệu 75% ", 70))
	d = importCopy(in)
	lines := []string{d.Title}
	for _, it := range d.Sections[0].Items {
		lines = append(lines, it.Label)
	}
	if !d.valid(in, true) || strings.Join(lines, " ") != in.Source {
		t.Fatal("text lost")
	}
	for _, raw := range []string{"Title\n" + strings.Repeat("Item\n", 49), "Title\n" + strings.Repeat("Group:\nItem\n", 11), strings.Repeat("x", 161)} {
		in.Source = raw
		if importCopy(in).valid(in, true) {
			t.Fatal("accepted truncated copy")
		}
	}
}
