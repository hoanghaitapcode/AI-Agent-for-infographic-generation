package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/identity"
)

type matchInput struct {
	ProjectID   string `json:"projectId,omitempty" jsonschema:"Optional known project. Omit unknown IDs to search your account."`
	ArtifactID  string `json:"artifactId,omitempty" jsonschema:"Optional known artifact. In a new chat with only an attachment omit this field."`
	SHA256      string `json:"sha256,omitempty" jsonschema:"Hex SHA-256 calculated from the original attachment bytes by the client."`
	ImageBase64 string `json:"imageBase64,omitempty" jsonschema:"Original file bytes in standard base64, up to 8 MiB decoded. Supply either this field or sha256."`
}

type matchResult struct {
	Status          string         `json:"status"`
	ProjectID       string         `json:"projectId,omitempty"`
	ArtifactID      string         `json:"artifactId,omitempty"`
	SourceVersionID string         `json:"sourceVersionId,omitempty"`
	Candidates      []versionMatch `json:"candidates,omitempty"`
	VersionNumbers  []int32        `json:"versionNumbers,omitempty"`
	HasMore         bool           `json:"hasMore,omitempty"`
}

type versionMatch struct {
	ProjectID     string `json:"projectId"`
	ProjectName   string `json:"projectName"`
	ArtifactID    string `json:"artifactId"`
	ArtifactName  string `json:"artifactName"`
	VersionID     string `json:"versionId"`
	VersionNumber int32  `json:"versionNumber"`
}

func (in matchInput) attachmentHash() (string, error) {
	if (in.SHA256 == "") == (in.ImageBase64 == "") {
		return "", errors.New("invalid_request: Supply either the attachment bytes or their SHA-256 digest.")
	}
	if in.SHA256 != "" {
		if len(in.SHA256) == 2*sha256.Size {
			if _, err := hex.DecodeString(in.SHA256); err == nil {
				return strings.ToLower(in.SHA256), nil
			}
		}
		return "", errors.New("invalid_request: Supply the 64-digit hex SHA-256 digest of the file.")
	}
	const maxSize = 8 << 20
	if len(in.ImageBase64) > base64.StdEncoding.EncodedLen(maxSize) {
		return "", errors.New("invalid_request: Use a file digest for attachments larger than 8 MiB.")
	}
	data, err := base64.StdEncoding.DecodeString(in.ImageBase64)
	if err != nil || len(data) == 0 || len(data) > maxSize {
		return "", errors.New("invalid_request: Invalid base64 attachment.")
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func (s *service) matchVersion(ctx context.Context, _ *sdk.CallToolRequest, in matchInput) (*sdk.CallToolResult, matchResult, error) {
	owner, ok := identity.UserID(ctx)
	if !ok || !owner.Valid {
		return nil, matchResult{}, errPNGAuth
	}
	var project, artifact pgtype.UUID
	if (in.ProjectID != "" && project.Scan(in.ProjectID) != nil) || (in.ArtifactID != "" && artifact.Scan(in.ArtifactID) != nil) {
		return nil, matchResult{}, errors.New("invalid_request: Supplied projectId and artifactId must be valid UUIDs.")
	}
	hash, err := in.attachmentHash()
	if err != nil {
		return nil, matchResult{}, err
	}
	rows, err := s.queries.MatchMCPImageVersions(ctx, dbgen.MatchMCPImageVersionsParams{
		ProjectID: project, ArtifactID: artifact, OwnerID: owner, ContentHash: hash,
	})
	if err != nil {
		return nil, matchResult{}, toolError(err)
	}
	out := matchResult{Status: "no_match"}
	switch len(rows) {
	case 0:
	case 1:
		row := rows[0]
		out.Status, out.SourceVersionID = "matched", row.ID.String()
		out.ProjectID, out.ArtifactID = row.ProjectID.String(), row.ArtifactID.String()
	default:
		out.Status = "ambiguous"
		if len(rows) > 20 {
			rows, out.HasMore = rows[:20], true
		}
		for _, row := range rows {
			out.Candidates = append(out.Candidates, versionMatch{
				ProjectID: row.ProjectID.String(), ProjectName: row.ProjectName,
				ArtifactID: row.ArtifactID.String(), ArtifactName: row.ArtifactName,
				VersionID: row.ID.String(), VersionNumber: row.VersionNumber,
			})
		}
	}
	for _, row := range rows {
		out.VersionNumbers = append(out.VersionNumbers, row.VersionNumber)
	}
	return nil, out, nil
}
