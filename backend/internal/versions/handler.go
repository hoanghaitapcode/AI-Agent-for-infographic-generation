package versions

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type Handler struct{ repository *Repository }

func NewHandler(repository *Repository) *Handler { return &Handler{repository} }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/projects/{id}/versions", h.list)
	r.Get("/projects/{id}/versions/{revision}", h.get)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	limit, offset, ok := httpapi.Pagination(w, r)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	items, err := h.repository.List(r.Context(), owner, id, limit, offset)
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	revision, err := strconv.ParseInt(chi.URLParam(r, "revision"), 10, 32)
	if err != nil || revision < 1 {
		httpapi.Error(w, 400, "invalid_request", "revision must be a positive 32-bit integer.")
		return
	}
	owner, _ := identity.UserID(r.Context())
	spec, err := h.repository.Get(r.Context(), owner, id, int32(revision))
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 200, spec)
}
