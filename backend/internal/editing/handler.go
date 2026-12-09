package editing

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
	"infocraft.local/api/internal/platform/textprovider"
)

type Handler struct {
	service  *Service
	provider textprovider.Provider
}

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func NewHandlerWithProvider(service *Service, provider textprovider.Provider) *Handler {
	return &Handler{service: service, provider: provider}
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/projects/{id}/document", h.get)
	r.Put("/projects/{id}/document", h.save)
	r.Post("/projects/{id}/edit-operations", h.applyOperations)
	r.Post("/projects/{id}/edit-proposals", h.proposeEdit)
	r.Get("/projects/{id}/artifacts/{artifactId}/document", h.get)
	r.Put("/projects/{id}/artifacts/{artifactId}/document", h.save)
	r.Post("/projects/{id}/artifacts/{artifactId}/edit-operations", h.applyOperations)
	r.Post("/projects/{id}/artifacts/{artifactId}/edit-proposals", h.proposeEdit)
	r.Post("/projects/{id}/artifacts/{artifactId}/image-versions/{versionId}/apply", h.applyImageVersion)
}

func (h *Handler) scope(w http.ResponseWriter, r *http.Request) (*Service, pgtype.UUID, bool) {
	project, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return nil, project, false
	}
	if raw := chi.URLParam(r, "artifactId"); raw != "" {
		document, ok := httpapi.UUID(w, raw)
		if !ok {
			return nil, project, false
		}
		return h.service.ForDocument(document), project, true
	}
	return h.service, project, true
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	service, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	spec, err := service.Get(r.Context(), owner, id)
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	httpapi.JSON(w, 200, spec)
}

func (h *Handler) save(w http.ResponseWriter, r *http.Request) {
	service, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	var input struct {
		BaseRevision int32           `json:"baseRevision"`
		Spec         json.RawMessage `json:"spec"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	owner, _ := identity.UserID(r.Context())
	spec, err := service.Save(r.Context(), owner, id, input.BaseRevision, input.Spec)
	writeResult(w, r, spec, err)
}

func (h *Handler) applyOperations(w http.ResponseWriter, r *http.Request) {
	service, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	var input EditRequest
	if !httpapi.Decode(w, r, &input) {
		return
	}
	owner, _ := identity.UserID(r.Context())
	spec, err := service.ApplyOperations(r.Context(), owner, id, input)
	writeResult(w, r, spec, err)
}

func writeResult(w http.ResponseWriter, r *http.Request, spec json.RawMessage, err error) {
	if err != nil {
		var conflict *Conflict
		var invalid *InvalidDocument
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

func (h *Handler) proposeEdit(w http.ResponseWriter, r *http.Request) {
	service, id, ok := h.scope(w, r)
	if !ok {
		return
	}
	var input ProposalRequest
	if !httpapi.Decode(w, r, &input) {
		return
	}
	owner, _ := identity.UserID(r.Context())
	proposal, err := service.ProposeEdit(r.Context(), owner, id, input, h.provider)
	if err != nil {
		var planner *PlannerError
		if errors.As(err, &planner) {
			httpapi.Error(w, planner.Status, planner.Code, planner.Message)
			return
		}
		writeResult(w, r, nil, err)
		return
	}
	httpapi.JSON(w, 200, proposal)
}
