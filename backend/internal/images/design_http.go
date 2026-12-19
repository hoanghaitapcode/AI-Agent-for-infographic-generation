package images

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/promptpipeline"
)

func (h *Handler) SuggestDesigns(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	var request struct {
		SourceOnly     bool   `json:"sourceOnly,omitempty"`
		Prompt         string `json:"prompt"`
		Locale         string `json:"locale"`
		OutputLanguage string `json:"outputLanguage,omitempty"`
	}
	if !httpapi.Decode(w, r, &request) {
		return
	}
	result, err := h.service.SuggestDesign(r.Context(), ownerIDFromContext(r), projectID.String(), promptpipeline.Input{
		Prompt: request.Prompt, SourceOnly: request.SourceOnly, Locale: request.Locale, OutputLanguage: request.OutputLanguage,
	})
	switch {
	case errors.Is(err, ErrProjectNotFound):
		httpapi.Error(w, http.StatusNotFound, "not_found", "Project not found.")
	case errors.Is(err, promptpipeline.ErrInvalidInput):
		httpapi.Error(w, http.StatusBadRequest, "design_content_invalid", "Provide meaningful content for the infographic.")
	case err != nil:
		httpapi.Error(w, http.StatusServiceUnavailable, "design_analysis_unavailable", "Design analysis is temporarily unavailable.")
	default:
		httpapi.JSON(w, http.StatusOK, struct {
			AnalysisID      string                          `json:"analysisId,omitempty"`
			Recommendations []promptpipeline.Recommendation `json:"recommendations"`
			Fallback        bool                            `json:"fallback,omitempty"`
		}{result.ID, result.Design.Recommendations, result.Design.RecommendationsFallback})
	}
}
