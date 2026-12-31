package images

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/platform/httpapi"
)

type CurrentPrices func(context.Context) (*billing.Prices, error)

// Routes registers image endpoints on the authenticated web router.
// Only providers with a price catalogue expose the pricing endpoint.
func (h *Handler) Routes(r chi.Router, currentPrices CurrentPrices) {
	r.Get("/capabilities", h.CapabilitiesHandler)
	if currentPrices != nil {
		r.Get("/images/pricing", func(w http.ResponseWriter, r *http.Request) {
			prices, err := currentPrices(r.Context())
			if err != nil {
				httpapi.Error(w, http.StatusServiceUnavailable, "pricing_unavailable", "Image pricing is temporarily unavailable.")
				return
			}
			httpapi.JSON(w, http.StatusOK, prices)
		})
	}
	h.studio.routes(r)

	r.Post("/assets/upload", h.UploadAssetHandler)
	r.Get("/assets/{id}", h.GetAssetHandler)
	r.Get("/jobs/{jobId}", h.GetJobHandler)

	const project = "/projects/{id}/images"
	r.Post(project+"/generate", h.GenerateImageHandler)
	r.Post(project+"/enhance-prompt", h.EnhancePromptHandler)
	r.Post(project+"/suggest-layouts", h.SuggestLayouts)
	r.Post(project+"/plan-poster", h.PlanPoster)
	r.Post(project+"/compose-poster", h.ComposePoster)
	r.Post(project+"/suggest-designs", h.SuggestDesigns)

	const artifact = "/projects/{id}/artifacts/{artifactId}"
	r.Post(artifact+"/images/generate", h.GenerateImageHandler)
	r.Post(artifact+"/images/edit", h.EditImageHandler)
	r.Post(artifact+"/images/enhance-prompt", h.EnhancePromptHandler)
	r.Get(artifact+"/image-versions", h.ListImageVersionsHandler)
	r.Get(artifact+"/jobs/latest", h.LatestArtifactJobHandler)
}
