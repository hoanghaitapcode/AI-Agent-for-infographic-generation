package images

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ArtifactDocument requires both parent membership and user ownership.
func (r *DBRepository) ArtifactDocument(ctx context.Context, projectID, ownerID, artifactID string) ([]byte, error) {
	var raw []byte
	err := r.db.QueryRow(ctx, `SELECT d.spec FROM documents d JOIN projects p ON p.id=d.project_id
		WHERE d.id=$1::uuid AND d.project_id=$2::uuid AND p.owner_id=$3::uuid`, artifactID, projectID, ownerID).Scan(&raw)
	return raw, err
}

func (r *DBRepository) LatestArtifactJob(ctx context.Context, projectID, ownerID, artifactID, kind string) (*Job, error) {
	if _, err := r.ArtifactDocument(ctx, projectID, ownerID, artifactID); err != nil {
		return nil, ErrProjectNotFound
	}
	var id pgtype.UUID
	err := r.db.QueryRow(ctx, `SELECT id FROM jobs WHERE project_id=$1::uuid AND document_id=$2::uuid AND kind=$3
		ORDER BY created_at DESC,id DESC LIMIT 1`, projectID, artifactID, kind).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return r.GetJobByIDAndOwner(ctx, id.String(), ownerID)
}

func (s *Service) LatestArtifactJob(ctx context.Context, projectID, ownerID, artifactID string) (*Job, error) {
	return s.latestArtifactJob(ctx, projectID, ownerID, artifactID, JobKindGenerate)
}

func (s *Service) latestArtifactJob(ctx context.Context, projectID, ownerID, artifactID, kind string) (*Job, error) {
	repo, ok := s.repo.(interface {
		LatestArtifactJob(context.Context, string, string, string, string) (*Job, error)
	})
	if !ok {
		return nil, ErrProjectNotFound
	}
	job, err := repo.LatestArtifactJob(ctx, projectID, ownerID, artifactID, kind)
	if err != nil || job == nil {
		return job, err
	}
	job, _, err = s.GetJobStatus(ctx, ownerID, job.ID)
	return job, err
}
