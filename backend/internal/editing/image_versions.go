package editing

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

func (h *Handler) applyImageVersion(w http.ResponseWriter, r *http.Request) {
	service, project, ok := h.scope(w, r)
	if !ok {
		return
	}
	version, ok := httpapi.UUID(w, chi.URLParam(r, "versionId"))
	if !ok {
		return
	}
	var input struct {
		TargetID     string `json:"targetId"`
		BaseRevision int32  `json:"baseRevision"`
	}
	if !httpapi.Decode(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.TargetID) == "" || input.BaseRevision < 1 {
		httpapi.Error(w, 400, "invalid_request", "targetId and baseRevision are required.")
		return
	}
	owner, _ := identity.UserID(r.Context())
	spec, err := service.ApplyImageVersion(r.Context(), owner, project, version, input.TargetID, input.BaseRevision)
	writeResult(w, r, spec, err)
}

func (s *Service) ApplyImageVersion(ctx context.Context, owner, project, version pgtype.UUID, target string, revision int32) (json.RawMessage, error) {
	image, err := s.queries.GetImageVersion(ctx, dbgen.GetImageVersionParams{
		OwnerID: owner, ProjectID: project, DocumentID: s.document, VersionID: version,
	})
	if err != nil {
		return nil, err
	}
	return s.commit(ctx, owner, project, revision, func(spec Spec) (Spec, error) {
		for _, element := range spec.Elements {
			if element["id"] == target && element["kind"] == "image" {
				element["assetId"] = image.AssetID.String()
				element["imageVersionId"] = image.ID.String()
				return spec, nil
			}
		}
		return Spec{}, &InvalidDocument{"The target image frame is missing."}
	})
}
