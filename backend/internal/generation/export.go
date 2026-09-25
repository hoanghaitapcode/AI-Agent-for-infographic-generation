package generation

import (
	"fmt"
	"net/http"
)

func (h *Handler) ExportHandler(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "png"
	}

	// For demo purpose, we will just render a default process template and serve it
	// In a real scenario we'd fetch the document spec from DB and render it
	svg, err := RenderSVG("process", TemplateData{
		PrimaryColor: "#126B5E",
		FontFamily:   "Noto Sans",
		Width:        1080,
		Height:       1440,
	})

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"infographic.%s\"", format))
	
	if format == "svg" {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte(svg))
	} else {
		// Fallback: Just return SVG content but with appropriate extension. 
		// For a full implementation, we'd use oksvg and rasterx here to convert SVG to PNG bytes.
		if format == "pdf" {
			w.Header().Set("Content-Type", "application/pdf")
		} else {
			w.Header().Set("Content-Type", "image/png")
		}
		w.Write([]byte(svg))
	}
}
