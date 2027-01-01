package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image/jpeg"
	"image/png"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"infocraft.local/api/internal/editing"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

const mimePNG = "image/png"

const PNGPrefix = Path + "/exports/"

var (
	errPNGAuth = errors.New("unauthenticated: An InfoCraft account is required.")
	errPNGID   = errors.New("invalid_request: Supply a valid jobId.")
)

type pngResult struct {
	JobID        string `json:"jobId"`
	ProjectID    string `json:"projectId"`
	ArtifactID   string `json:"artifactId"`
	VersionID    string `json:"versionId,omitempty"`
	Status       string `json:"status"`
	DownloadPath string `json:"downloadPath,omitempty"`
	ErrorCode    string `json:"errorCode,omitempty"`
}

func (s *service) renderPNG(ctx context.Context, jobID string) (pngResult, []byte, error) {
	owner, ok := identity.UserID(ctx)
	if !ok || !owner.Valid {
		return pngResult{}, nil, errPNGAuth
	}
	var id pgtype.UUID
	if id.Scan(jobID) != nil || !id.Valid {
		return pngResult{}, nil, errPNGID
	}
	job, _, err := s.images.GetJobStatus(ctx, owner.String(), id.String())
	if err != nil {
		return pngResult{}, nil, err
	}
	spec, err := s.exportSpec(ctx, job.Kind, id, owner)
	if err != nil {
		return pngResult{}, nil, err
	}
	out := pngResult{JobID: job.ID, ProjectID: job.ProjectID, ArtifactID: job.DocumentID, VersionID: job.VersionID, Status: job.Status}
	if job.ErrorCode != nil {
		out.ErrorCode = *job.ErrorCode
	}
	if job.Status != "succeeded" {
		return out, nil, nil
	}
	if job.ResultAssetID == nil {
		return pngResult{}, nil, errors.New("completed MCP job is missing its image")
	}
	asset, data, err := s.images.GetAssetData(ctx, owner.String(), *job.ResultAssetID)
	if err != nil {
		return pngResult{}, nil, err
	}
	if spec == nil {
		data, err = providerPNG(asset.MIMEType, data)
	} else {
		spec, parseErr := editing.Parse(spec)
		if parseErr != nil {
			return pngResult{}, nil, parseErr
		}
		data, err = renderDesignPNG(ctx, spec, data)
	}
	if err != nil {
		return pngResult{}, nil, err
	}
	// Original image bytes already have a fingerprint in assets. Record the
	// actual delivered file if this export rendered layers or converted a JPEG.
	if job.VersionID != "" && (spec != nil || asset.MIMEType != mimePNG) {
		var version pgtype.UUID
		if err := version.Scan(job.VersionID); err != nil {
			return pngResult{}, nil, err
		}
		digest := sha256.Sum256(data)
		params := dbgen.RecordMCPExportHashParams{
			VersionID: version, ContentHash: hex.EncodeToString(digest[:]),
		}
		if spec == nil {
			if err := params.SourceAssetID.Scan(*job.ResultAssetID); err != nil {
				return pngResult{}, nil, err
			}
		}
		if err := s.queries.RecordMCPExportHash(ctx, params); err != nil {
			return pngResult{}, nil, err
		}
	}
	out.DownloadPath = PNGPrefix + job.ID + ".png"
	return out, data, nil
}

func (s *service) exportSpec(ctx context.Context, kind string, id, owner pgtype.UUID) ([]byte, error) {
	if kind == images.JobKindEdit {
		return nil, nil
	}
	snapshot, err := s.queries.GetMCPDesignSnapshot(ctx, dbgen.GetMCPDesignSnapshotParams{
		JobID: id, OwnerID: owner, TargetID: illustrationID, KeyPrefix: designKeyPrefix,
	})
	if err != nil {
		return nil, err
	}
	if snapshot.Output == outputPNG {
		return nil, nil
	}
	return snapshot.Spec, nil
}

func providerPNG(mimeType string, data []byte) ([]byte, error) {
	switch mimeType {
	case mimePNG:
		return data, nil
	case "image/jpeg":
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		var output bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := encoder.Encode(&output, img); err != nil {
			return nil, err
		}
		return output.Bytes(), nil
	default:
		return nil, errors.New("unsupported provider image type")
	}
}

func (s *service) png(ctx context.Context, _ *sdk.CallToolRequest, in jobInput) (*sdk.CallToolResult, pngResult, error) {
	out, data, err := s.renderPNG(ctx, in.JobID)
	if err != nil {
		if !errors.Is(err, errPNGAuth) && !errors.Is(err, errPNGID) && !errors.Is(err, errPNGText) {
			err = toolError(err)
		}
		return nil, pngResult{}, err
	}
	if len(data) == 0 {
		return nil, out, nil
	}
	return &sdk.CallToolResult{Content: []sdk.Content{
		&sdk.TextContent{Text: "The PNG is ready. Authenticated download: " + out.DownloadPath},
		&sdk.ImageContent{Data: data, MIMEType: mimePNG},
	}}, out, nil
}

// PNGHandler lets clients save the same image using their MCP credentials.
func PNGHandler(pool *pgxpool.Pool, imageService *images.Service) http.HandlerFunc {
	s := &service{queries: dbgen.New(pool), images: imageService}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		_, data, err := s.renderPNG(r.Context(), chi.URLParam(r, "jobId"))
		switch {
		case errors.Is(err, errPNGAuth):
			httpapi.Error(w, http.StatusUnauthorized, "unauthenticated", "An InfoCraft account is required.")
		case errors.Is(err, errPNGID):
			httpapi.Error(w, http.StatusBadRequest, "invalid_request", "Supply a valid jobId.")
		case errors.Is(err, images.ErrJobNotFound), errors.Is(err, pgx.ErrNoRows):
			httpapi.Error(w, http.StatusNotFound, "not_found", "The requested infographic is unavailable.")
		case errors.Is(err, errPNGText):
			httpapi.Error(w, http.StatusUnprocessableEntity, "unsupported_text", "Choose editor or revise the text to export this infographic.")
		case err != nil:
			httpapi.Error(w, http.StatusServiceUnavailable, "service_unavailable", "The PNG could not be exported.")
		case len(data) == 0:
			httpapi.Error(w, http.StatusConflict, "png_not_ready", "A successful image job is required to export the PNG.")
		default:
			w.Header().Set("Content-Type", mimePNG)
			w.Header().Set("Content-Disposition", "attachment; filename=infocraft.png")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			_, _ = w.Write(data)
		}
	}
}
