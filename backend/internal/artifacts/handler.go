package artifacts

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

// Routes can be registered on the main router; authentication is required here
// as well so forgetting an outer middleware never exposes these endpoints.
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(httpapi.RequireUser)
		r.Get("/projects/{id}/artifacts", h.list)
		r.Post("/projects/{id}/artifacts", h.create)
		r.Get("/projects/{id}/artifacts/{artifactId}", h.get)
		r.Patch("/projects/{id}/artifacts/{artifactId}", h.update)
		r.Delete("/projects/{id}/artifacts/{artifactId}", h.delete)
	})
}

func ids(w http.ResponseWriter, r *http.Request, withArtifact bool) (pgtype.UUID, pgtype.UUID, bool) {
	project, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return project, pgtype.UUID{}, false
	}
	if !withArtifact {
		return project, pgtype.UUID{}, true
	}
	artifact, ok := httpapi.UUID(w, chi.URLParam(r, "artifactId"))
	return project, artifact, ok
}

func respondError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, ErrInvalidName) || errors.Is(err, ErrInvalidPrompt) || errors.Is(err, ErrEmptyPatch) {
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	httpapi.ServiceError(w, r, err)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	project, _, ok := ids(w, r, false)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	items, err := h.service.List(r.Context(), owner, project)
	if err != nil {
		respondError(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	project, _, ok := ids(w, r, false)
	if !ok {
		return
	}
	var input Input
	if !httpapi.Decode(w, r, &input) {
		return
	}
	owner, _ := identity.UserID(r.Context())
	result, err := h.service.Create(r.Context(), owner, project, input)
	if err != nil {
		respondError(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, result)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	project, artifact, ok := ids(w, r, true)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	result, err := h.service.Get(r.Context(), owner, project, artifact)
	if err != nil {
		respondError(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, result)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	project, artifact, ok := ids(w, r, true)
	if !ok {
		return
	}
	var input Input
	if !httpapi.Decode(w, r, &input) {
		return
	}
	owner, _ := identity.UserID(r.Context())
	result, err := h.service.Update(r.Context(), owner, project, artifact, input)
	if err != nil {
		respondError(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"artifact": result})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	project, artifact, ok := ids(w, r, true)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	if err := h.service.Delete(r.Context(), owner, project, artifact); err != nil {
		if billing.WriteError(w, err) {
			return
		}
		respondError(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusNoContent, nil)
}
