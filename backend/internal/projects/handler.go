package projects

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service} }

func (h *Handler) Routes(r chi.Router) {
	r.Post("/projects", h.create)
	r.Get("/projects", h.list)
	r.Get("/projects/{id}", h.get)
	r.Get("/projects/{id}/preview", h.preview)
	r.Delete("/projects/{id}", h.delete)
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	result, err := h.service.Preview(r.Context(), owner, id)
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, result)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	owner, _ := identity.UserID(r.Context())
	result, err := h.service.Create(r.Context(), owner, input.Name)
	if errors.Is(err, ErrInvalidName) {
		httpapi.Error(w, 400, "invalid_request", err.Error())
		return
	}
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 201, result)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := httpapi.Pagination(w, r)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	items, err := h.service.List(r.Context(), owner, limit, offset)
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
	owner, _ := identity.UserID(r.Context())
	project, err := h.service.Get(r.Context(), owner, id)
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 200, map[string]any{"project": project})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	if err := h.service.Delete(r.Context(), owner, id); err != nil {
		if billing.WriteError(w, err) {
			return
		}
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 204, nil)
}
