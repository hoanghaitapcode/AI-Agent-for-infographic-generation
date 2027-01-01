package images

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

func (s *Service) attachImageVersion(ctx context.Context, job *Job) error {
	if job.paid != nil {
		if !s.wallet.Enabled() {
			return billing.Unavailable
		}
		charge, err := s.wallet.Charge(ctx, job.ID)
		if err != nil {
			return err
		}
		if charge == nil {
			return billing.Unavailable
		}
		job.CreditCharge = charge
	}
	repo, ok := s.repo.(*DBRepository)
	if !ok || job.Status != statusSucceeded {
		return nil
	}
	var id pgtype.UUID
	if err := id.Scan(job.ID); err != nil {
		return err
	}
	version, err := repo.queries.GetImageVersionIDByJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	job.VersionID = version.String()
	return nil
}

type ImageVersion struct {
	JobID           string    `json:"jobId,omitempty"`
	VersionID       string    `json:"versionId"`
	VersionNumber   int32     `json:"versionNumber"`
	ParentVersionID *string   `json:"parentVersionId"`
	Operation       string    `json:"operation"`
	AssetID         string    `json:"assetId"`
	AssetURL        string    `json:"assetUrl"`
	CreatedAt       time.Time `json:"createdAt"`
}

func imageVersion(row dbgen.ImageVersion) ImageVersion {
	version := ImageVersion{
		VersionID: row.ID.String(), VersionNumber: row.VersionNumber,
		Operation: row.Operation, AssetID: row.AssetID.String(),
		AssetURL: "/api/v1/assets/" + row.AssetID.String(), CreatedAt: row.CreatedAt.Time,
	}
	if row.JobID.Valid && row.Operation == operationGenerate {
		version.JobID = row.JobID.String()
	}
	if row.ParentVersionID.Valid {
		id := row.ParentVersionID.String()
		version.ParentVersionID = &id
	}
	return version
}

// ResolveSourceVersion resolves an edit source within the caller's artifact.
// Freeze the returned AssetID and VersionID on the edit job at reservation.
func (s *Service) ResolveSourceVersion(ctx context.Context, owner, project, artifact, version pgtype.UUID) (ImageVersion, error) {
	repo, ok := s.repo.(*DBRepository)
	if !ok {
		return ImageVersion{}, pgx.ErrNoRows
	}
	row, err := repo.queries.GetImageVersion(ctx, dbgen.GetImageVersionParams{
		OwnerID: owner, ProjectID: project, DocumentID: artifact, VersionID: version,
	})
	if err != nil {
		return ImageVersion{}, err
	}
	return imageVersion(row), nil
}

func (h *Handler) ListImageVersionsHandler(w http.ResponseWriter, r *http.Request) {
	project, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
	if !ok {
		return
	}
	artifact, ok := httpapi.UUID(w, chi.URLParam(r, "artifactId"))
	if !ok {
		return
	}
	limit := int64(20)
	query := r.URL.Query()
	if query.Has("limit") {
		var err error
		limit, err = strconv.ParseInt(query.Get("limit"), 10, 32)
		if err != nil || limit < 1 || limit > 100 {
			httpapi.Error(w, 400, "invalid_request", "limit must be between 1 and 100.")
			return
		}
	}
	var before pgtype.Int4
	if query.Has("before") {
		number, err := strconv.ParseInt(query.Get("before"), 10, 32)
		if err != nil || number < 1 {
			httpapi.Error(w, 400, "invalid_request", "before must be a positive version number.")
			return
		}
		before = pgtype.Int4{Int32: int32(number), Valid: true}
	}
	repo, ok := h.service.repo.(*DBRepository)
	if !ok {
		httpapi.ServiceError(w, r, pgx.ErrNoRows)
		return
	}
	owner, _ := identity.UserID(r.Context())
	ctx := r.Context()
	if _, err := repo.queries.CheckImageVersionScope(ctx, dbgen.CheckImageVersionScopeParams{
		DocumentID: artifact, ProjectID: project, OwnerID: owner,
	}); err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	rows, err := repo.queries.ListImageVersions(ctx, dbgen.ListImageVersionsParams{
		DocumentID: artifact, ProjectID: project, OwnerID: owner,
		BeforeNumber: before, PageSize: int32(limit) + 1,
	})
	if err != nil {
		httpapi.ServiceError(w, r, err)
		return
	}
	var nextBefore *int32
	if len(rows) > int(limit) {
		rows = rows[:limit]
		nextBefore = &rows[len(rows)-1].VersionNumber
	}
	items := make([]ImageVersion, 0, len(rows))
	for _, row := range rows {
		items = append(items, imageVersion(row))
	}
	httpapi.JSON(w, 200, map[string]any{"items": items, "nextBefore": nextBefore})
}
