package credentials

import (
	"errors"
	"mime"
	"net/http"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

type Handler struct{ vault *Vault }

func NewHandler(vault *Vault) *Handler { return &Handler{vault: vault} }

// Routes registers relative to /api/v1. Mount under the existing session and
// CSRF middleware, as for the other authenticated browser APIs.
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(httpapi.RequireUser)
		r.Get("/me/image-credentials", h.list)
		r.Post("/me/image-credentials", h.add)
		r.Delete("/me/image-credentials/{credentialId}", h.revoke)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	if h.vault == nil {
		credentialError(w, ErrConfiguration)
		return
	}
	owner, _ := identity.UserID(r.Context())
	items, err := h.vault.List(r.Context(), owner.String())
	if err != nil {
		credentialError(w, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"credentials": items})
}

func (h *Handler) add(w http.ResponseWriter, r *http.Request) {
	if h.vault == nil {
		credentialError(w, ErrConfiguration)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		httpapi.Error(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Expected application/json.")
		return
	}
	var input struct {
		Provider Provider `json:"provider"`
		Label    string   `json:"label"`
		APIKey   string   `json:"apiKey"`
	}
	// Decode emits a fixed public error even when untrusted JSON field names
	// or decoder errors contain the submitted credential.
	if !httpapi.Decode(w, r, &input) {
		return
	}
	owner, _ := identity.UserID(r.Context())
	item, err := h.vault.Add(r.Context(), owner.String(), input.Provider, input.Label, input.APIKey)
	if err != nil {
		credentialError(w, err)
		return
	}
	httpapi.JSON(w, http.StatusCreated, map[string]any{"credential": item})
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	if h.vault == nil {
		credentialError(w, ErrConfiguration)
		return
	}
	credential, ok := httpapi.UUID(w, chi.URLParam(r, "credentialId"))
	if !ok {
		return
	}
	owner, _ := identity.UserID(r.Context())
	if err := h.vault.Revoke(r.Context(), owner.String(), credential.String()); err != nil {
		credentialError(w, err)
		return
	}
	httpapi.JSON(w, http.StatusNoContent, nil)
}

func credentialError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInput):
		httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Invalid image credential input.")
	case errors.Is(err, ErrNotFound):
		httpapi.Error(w, http.StatusNotFound, "not_found", "Image credential not found.")
	case errors.Is(err, ErrConfiguration):
		httpapi.Error(w, http.StatusServiceUnavailable, "image_credentials_unconfigured", "Personal image credentials are not configured.")
	default:
		// Do not send or log driver, decoder or upstream error text.
		httpapi.Error(w, http.StatusServiceUnavailable, "image_credentials_unavailable", "Image credential storage is unavailable.")
	}
}
