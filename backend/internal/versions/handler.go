package versions

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type Handler struct {
	repository     *Repository
	restoreService *RestoreService
}

func NewHandler(repository *Repository, restoreService ...*RestoreService) *Handler {
	var rs *RestoreService
	if len(restoreService) > 0 {
		rs = restoreService[0]
	}
	return &Handler{repository: repository, restoreService: rs}
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/projects/{id}/versions", h.list)
	r.Get("/projects/{id}/versions/{revision}", h.get)
	r.Post("/projects/{id}/restore", h.restore)
	r.Get("/projects/{id}/artifacts/{artifactId}/versions", h.list)
	r.Get("/projects/{id}/artifacts/{artifactId}/versions/{revision}", h.get)
	r.Post("/projects/{id}/artifacts/{artifactId}/restore", h.restore)
}

func (h *Handler) scope(w http.ResponseWriter, r *http.Request) (*Handler, pgtype.UUID, bool) {
	project, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return nil, project, false
	}
	if raw := chi.URLParam(r, "artifactId"); raw != "" {
		document, ok := httpapi.UUID(w, raw)
		if !ok {
			return nil, project, false
		}
		scoped := *h
		scoped.repository = h.repository.ForDocument(document)
		if h.restoreService != nil {
			scoped.restoreService = h.restoreService.ForDocument(document)
		}
		return &scoped, project, true
	}
	return h, project, true
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	scoped, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	limit, offset, ok := httpapi.Pagination(w, r)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	items, err := scoped.repository.List(r.Context(), owner, id, limit, offset)
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	scoped, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	revision, err := strconv.ParseInt(chi.URLParam(r, "revision"), 10, 32)
	if err != nil || revision < 1 {
		httpapi.Error(w, 400, "invalid_request", "revision must be a positive 32-bit integer.")
		return
	}
	owner, _ := identity.UserID(r.Context())
	spec, err := scoped.repository.Get(r.Context(), owner, id, int32(revision))
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 200, spec)
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	if h.restoreService == nil {
		httpapi.Error(w, 501, "not_implemented", "Restore endpoint is not configured.")
		return
	}
	scoped, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	var input struct {
		SourceRevision int32 `json:"sourceRevision"`
		BaseRevision   int32 `json:"baseRevision"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	if input.SourceRevision < 1 || input.BaseRevision < 1 {
		httpapi.Error(w, 400, "invalid_request", "sourceRevision and baseRevision must be positive integers.")
		return
	}
	owner, _ := identity.UserID(r.Context())
	spec, err := scoped.restoreService.Restore(r.Context(), owner, id, input.SourceRevision, input.BaseRevision)
	if err != nil {
		var conflict *editing.Conflict
		var invalid *editing.InvalidDocument
		switch {
		case errors.As(err, &conflict):
			httpapi.JSON(w, 409, map[string]any{"error": map[string]any{"code": "revision_conflict", "message": conflict.Error(), "currentRevision": conflict.CurrentRevision}})
		case errors.As(err, &invalid):
			httpapi.Error(w, 422, "invalid_document", invalid.Message)
		default:
			httpapi.ServiceError(w, r, err)
		}
		return
	}
	httpapi.JSON(w, 200, spec)
}
