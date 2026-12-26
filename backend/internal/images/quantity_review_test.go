package images

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewQuantities(t *testing.T) {
	for _, tc := range []struct {
		prompt, goal, copy string
		want               int
	}{
		{"Thuyết trình", "Bài nói 60 giây", "60 giây: 70% doanh nghiệp giảm 40% chi phí", 2},
		{"Tháng 1 có 120 lượt mượn", "", "120 đầu sách", 1},
		{"Tháng 1 có 120 lượt mượn", "", "120 lượt mượn", 0},
		{"32/80 thành viên", "", "32 thành viên = 40%", 0},
		{"01/02/2025", "", "50%", 1},
		{"2.5/10", "", "50%", 1},
		{"Tháng 1 có 120 lượt mượn. Tháng 2 có 90 lượt mượn.", "", "Giảm 30 lượt, 30 đơn hàng", 1},
		{"32/80 thành viên", "", "32/80 = 45%", 1},
		{"Tỷ lệ từ 60% lên 75%", "", "Tăng 15 điểm phần trăm, tương đối 25%", 0},
		{"Tỷ lệ từ 0% lên 75%", "", "Tăng tương đối 25%", 1},
		{"Bốn mùa", "", "Nhiệt độ hôm nay 35°C", 1},
		{"Tin học", "", "Bước 1: HTML5, SQ3R, GPT-4, 16:9", 0},
		{"Tài chính", "", "Chi phí $500, tăng 2,5%", 2},
		{"Tài chính", "", "Tiết kiệm 12 triệu đồng", 1},
		{"Tăng 40%", "", "Tăng 140%", 1},
		{"Thiết kế", "Mục tiêu 40%", "40% khách hàng hài lòng", 1},
	} {
		t.Run(tc.copy, func(t *testing.T) {
			s := contentSnapshot{Approved: true, Input: contentInput{Prompt: tc.prompt, Goal: tc.goal}, Draft: contentDraft{Title: "Chủ đề", Sections: []contentSection{{Items: []contentItem{{Description: tc.copy, Origin: "user"}, {Label: "100%", Excluded: true}}}, {Heading: "98%", Excluded: true}}}}
			w := httptest.NewRecorder()
			s.respond(w)
			var out struct {
				QuantityWarnings []struct{ Path, Value string }
				Approved         bool
			}
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || !out.Approved || len(out.QuantityWarnings) != tc.want {
				t.Fatalf("warnings = %+v, want %d", out, tc.want)
			}
			for _, v := range out.QuantityWarnings {
				if v.Path != "sections[0].items[0].description" || v.Value == "" {
					t.Fatal(v)
				}
			}
		})
	}
}

func TestQuantityReplay(t *testing.T) {
	if os.Getenv("QUALITY_EVIDENCE") != "1" {
		t.Skip("requires local content benchmark results")
	}
	root := "../../../output/quality/content-only"
	total := 0
	results := map[string][]quantityWarning{}
	for _, run := range []string{"Brief40", "Diverse24", "Combined10", "Evidence"} {
		files, err := filepath.Glob(filepath.Join(root, run, "*", "analysis.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			var a struct {
				Input   contentInput
				Draft   contentDraft
				Success bool
			}
			qualityRead(t, path, &a)
			if !a.Success {
				continue
			}
			if run != "Evidence" {
				total++
			}
			key := run + "/" + filepath.Base(filepath.Dir(path))
			results[key] = (contentSnapshot{Input: a.Input, Draft: a.Draft}).quantityWarnings()
		}
	}
	qualitySave(t, filepath.Join(root, "Evidence", "warnings.json"), results)
	if total != 68 {
		t.Fatalf("got %d historical drafts", total)
	}
	for k, want := range map[string]string{"Brief40/B09-B": "40% 20%", "Combined10/B09": "70% 40%"} {
		var percentages []string
		for _, w := range results[k] {
			if strings.HasSuffix(w.Value, "%") {
				percentages = append(percentages, w.Value)
			}
		}
		if strings.Join(percentages, " ") != want {
			t.Errorf("%s: %v", k, results[k])
		}
	}
}
