package generation

import (
	"encoding/json"
	"net/http"
	"strings"
)

type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

func (h *Handler) AnalyzeHandler(w http.ResponseWriter, r *http.Request) {
	var req InputRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	contentLower := strings.ToLower(req.Content)
	suggestedType := "process"
	reasoning := "Dựa trên nội dung, có vẻ đây là một quy trình các bước."

	if strings.Contains(contentLower, "so sánh") || strings.Contains(contentLower, "vs") {
		suggestedType = "comparison"
		reasoning = "Nội dung mang tính chất đối chiếu hai hoặc nhiều thực thể."
	} else if strings.Contains(contentLower, "thống kê") || strings.Contains(contentLower, "tỉ lệ") || strings.Contains(contentLower, "%") {
		suggestedType = "statistics"
		reasoning = "Có nhiều số liệu thống kê được tìm thấy."
	} else if strings.Contains(contentLower, "năm") || strings.Contains(contentLower, "tháng") || strings.Contains(contentLower, "lịch sử") {
		suggestedType = "timeline"
		reasoning = "Phát hiện chuỗi sự kiện theo thời gian."
	} else if strings.Contains(contentLower, "cấu trúc") || strings.Contains(contentLower, "tổ chức") {
		suggestedType = "hierarchy"
		reasoning = "Mô tả một hệ thống phân cấp."
	}

	res := AnalysisResult{
		SuggestedType:  suggestedType,
		Confidence:     0.87,
		Reasoning:      reasoning,
		ProcessingTime: 120,
		BrandKitOptions: []BrandKitPreset{
			{ID: "bk1", Name: "Modern Green", PrimaryColor: "#126B5E", FontFamily: "Noto Sans"},
			{ID: "bk2", Name: "Tech Blue", PrimaryColor: "#2563EB", FontFamily: "Inter"},
			{ID: "bk3", Name: "Warm Orange", PrimaryColor: "#F97316", FontFamily: "Roboto"},
		},
		SuggestedTemplates: []Template{
			{ID: suggestedType + "-01", Name: "Mẫu " + suggestedType + " 1", Industry: "General", Type: suggestedType, ThumbnailUrl: "/api/v1/render?preview=" + suggestedType},
			{ID: suggestedType + "-02", Name: "Mẫu " + suggestedType + " 2", Industry: "General", Type: suggestedType, ThumbnailUrl: "/api/v1/render?preview=" + suggestedType},
			{ID: suggestedType + "-03", Name: "Mẫu " + suggestedType + " 3", Industry: "General", Type: suggestedType, ThumbnailUrl: "/api/v1/render?preview=" + suggestedType},
			{ID: suggestedType + "-04", Name: "Mẫu " + suggestedType + " 4", Industry: "General", Type: suggestedType, ThumbnailUrl: "/api/v1/render?preview=" + suggestedType},
			{ID: suggestedType + "-05", Name: "Mẫu " + suggestedType + " 5", Industry: "General", Type: suggestedType, ThumbnailUrl: "/api/v1/render?preview=" + suggestedType},
			{ID: suggestedType + "-06", Name: "Mẫu " + suggestedType + " 6", Industry: "General", Type: suggestedType, ThumbnailUrl: "/api/v1/render?preview=" + suggestedType},
		},
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(res)
}

func (h *Handler) SuggestTemplatesHandler(w http.ResponseWriter, r *http.Request) {
	industry := r.URL.Query().Get("industry")
	t := r.URL.Query().Get("type")
	if t == "" {
		t = "process"
	}

	templates := []Template{
		{ID: t + "-01", Name: "Mẫu cơ bản", Industry: industry, Type: t, ThumbnailUrl: "/api/v1/render?preview=" + t},
		{ID: t + "-02", Name: "Mẫu nâng cao", Industry: industry, Type: t, ThumbnailUrl: "/api/v1/render?preview=" + t},
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"templates": templates})
}

func (h *Handler) RenderHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		// Mock preview for thumbnail
		previewType := r.URL.Query().Get("preview")
		if previewType == "" {
			previewType = "process"
		}
		
		svg, err := RenderSVG(previewType, TemplateData{
			PrimaryColor: "#126B5E",
			FontFamily:   "Noto Sans",
			Width:        300,
			Height:       400,
		})
		
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte(svg))
		return
	}

	var req RenderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.BrandKit.PrimaryColor == "" {
		req.BrandKit.PrimaryColor = "#126B5E"
	}
	if req.BrandKit.FontFamily == "" {
		req.BrandKit.FontFamily = "Noto Sans"
	}
	if req.Canvas.Width == 0 {
		req.Canvas.Width = 1080
	}
	if req.Canvas.Height == 0 {
		req.Canvas.Height = 1440
	}

	data := TemplateData{
		PrimaryColor: req.BrandKit.PrimaryColor,
		FontFamily:   req.BrandKit.FontFamily,
		Width:        req.Canvas.Width,
		Height:       req.Canvas.Height,
	}

	svg, err := RenderSVG(req.Type, data)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write([]byte(svg))
}
