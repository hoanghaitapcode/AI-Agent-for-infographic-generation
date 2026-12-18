package mcp

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
)

type editInput struct {
	ProjectID       string `json:"projectId" jsonschema:"Project of the existing infographic"`
	ArtifactID      string `json:"artifactId" jsonschema:"Artifact of the existing infographic"`
	SourceVersionID string `json:"sourceVersionId" jsonschema:"Version ID of the image to edit. Use list_infographic_versions to resolve a version number."`
	Prompt          string `json:"prompt" jsonschema:"The user's requested changes to the source image"`
	IdempotencyKey  string `json:"idempotencyKey" jsonschema:"Stable unique key per edit. Reuse on retries of that edit."`
}

func (s *service) edit(ctx context.Context, _ *sdk.CallToolRequest, in editInput) (*sdk.CallToolResult, jobResult, error) {
	owner, ok := identity.UserID(ctx)
	if !ok || !owner.Valid {
		return nil, jobResult{}, errors.New("unauthenticated: An InfoCraft account is required.")
	}
	params := images.EditImageParams{
		OwnerID: owner, Prompt: strings.TrimSpace(in.Prompt), IdempotencyKey: strings.TrimSpace(in.IdempotencyKey),
	}
	if params.ProjectID.Scan(in.ProjectID) != nil || !params.ProjectID.Valid ||
		params.ArtifactID.Scan(in.ArtifactID) != nil || !params.ArtifactID.Valid ||
		params.SourceVersionID.Scan(in.SourceVersionID) != nil || !params.SourceVersionID.Valid {
		return nil, jobResult{}, errors.New("invalid_request: Supply valid projectId, artifactId and sourceVersionId values.")
	}
	if params.Prompt == "" || !params.Selection.Accepts(params.Prompt) || strings.ContainsRune(params.Prompt, 0) ||
		params.IdempotencyKey == "" || len(params.IdempotencyKey) > 200 || strings.ContainsRune(params.IdempotencyKey, 0) {
		return nil, jobResult{}, errors.New("invalid_request: Supply an edit prompt of at most 10000 characters and a stable idempotencyKey of 1–200 bytes.")
	}
	job, err := s.images.EditImage(ctx, params)
	switch {
	case err == nil:
		return nil, result(job), nil
	case errors.Is(err, images.ErrInvalidMediaType):
		return nil, jobResult{}, errors.New("unsupported_media_type: The source version must contain a PNG or JPEG image.")
	case errors.Is(err, images.ErrFileTooLarge):
		return nil, jobResult{}, errors.New("file_too_large: The source image exceeds 8 MiB.")
	default:
		return nil, jobResult{}, toolError(err)
	}
}

type versionListInput struct {
	ProjectID     string `json:"projectId"`
	ArtifactID    string `json:"artifactId"`
	BeforeVersion int32  `json:"beforeVersion,omitempty" jsonschema:"Use nextBefore from the previous page to list older versions."`
}

type versionChoice struct {
	VersionID       string `json:"versionId"`
	VersionNumber   int32  `json:"versionNumber"`
	ParentVersionID string `json:"parentVersionId,omitempty"`
	JobID           string `json:"jobId"`
	AssetPath       string `json:"assetPath"`
}

type versionListResult struct {
	ProjectID  string          `json:"projectId"`
	ArtifactID string          `json:"artifactId"`
	Versions   []versionChoice `json:"versions"`
	NextBefore int32           `json:"nextBefore,omitempty"`
}

func (s *service) listVersions(ctx context.Context, _ *sdk.CallToolRequest, in versionListInput) (*sdk.CallToolResult, versionListResult, error) {
	owner, ok := identity.UserID(ctx)
	if !ok || !owner.Valid {
		return nil, versionListResult{}, errors.New("unauthenticated: An InfoCraft account is required.")
	}
	var project, artifact pgtype.UUID
	if project.Scan(in.ProjectID) != nil || !project.Valid || artifact.Scan(in.ArtifactID) != nil || !artifact.Valid || in.BeforeVersion < 0 {
		return nil, versionListResult{}, errors.New("invalid_request: Supply valid projectId and artifactId values and an optional positive beforeVersion.")
	}
	if _, err := s.queries.CheckImageVersionScope(ctx, dbgen.CheckImageVersionScopeParams{OwnerID: owner, ProjectID: project, DocumentID: artifact}); err != nil {
		return nil, versionListResult{}, toolError(err)
	}
	const pageSize = 20
	rows, err := s.queries.ListImageVersions(ctx, dbgen.ListImageVersionsParams{
		OwnerID: owner, ProjectID: project, DocumentID: artifact, PageSize: pageSize + 1,
		BeforeNumber: pgtype.Int4{Int32: in.BeforeVersion, Valid: in.BeforeVersion > 0},
	})
	if err != nil {
		return nil, versionListResult{}, toolError(err)
	}
	out := versionListResult{ProjectID: project.String(), ArtifactID: artifact.String()}
	if len(rows) > pageSize {
		rows = rows[:pageSize]
		out.NextBefore = rows[pageSize-1].VersionNumber
	}
	out.Versions = make([]versionChoice, 0, len(rows))
	for _, row := range rows {
		out.Versions = append(out.Versions, versionChoice{
			VersionID: row.ID.String(), VersionNumber: row.VersionNumber, ParentVersionID: row.ParentVersionID.String(),
			JobID: row.JobID.String(), AssetPath: AssetPrefix + row.AssetID.String(),
		})
	}
	return nil, out, nil
}
