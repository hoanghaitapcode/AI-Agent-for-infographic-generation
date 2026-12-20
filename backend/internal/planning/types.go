package planning

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
)

type scope struct {
	owner, project, artifact pgtype.UUID
}

type snapshotIdentity struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"projectId"`
	ArtifactID string    `json:"artifactId"`
	CreatedAt  time.Time `json:"createdAt"`
}

type sourceProvenance struct {
	SubmittedURL         string    `json:"submittedUrl"`
	FinalURL             string    `json:"finalUrl"`
	FetchedAt            time.Time `json:"fetchedAt"`
	ExtractorVersion     string    `json:"extractorVersion"`
	ExtractedContentHash string    `json:"extractedContentHash"`
	EditedByUser         bool      `json:"editedByUser"`
}

type source struct {
	snapshotIdentity
	Kind           string            `json:"kind"`
	Title          string            `json:"title"`
	Text           string            `json:"text"`
	ContentHash    string            `json:"contentHash"`
	ParentSourceID pgtype.UUID       `json:"parentSourceId"`
	Provenance     *sourceProvenance `json:"provenance"`
}

type briefContent struct {
	Topic            string          `json:"topic,omitempty"`
	MainMessage      string          `json:"mainMessage,omitempty"`
	Goal             string          `json:"goal"`
	Audience         string          `json:"audience"`
	Detail           string          `json:"detail"`
	ContentLanguage  string          `json:"contentLanguage"`
	DesiredPageCount json.RawMessage `json:"desiredPageCount"`
	MustKeepNotes    []string        `json:"mustKeepNotes"`
}

type brief struct {
	snapshotIdentity
	briefContent
}

type workspace struct {
	ProjectID         string      `json:"projectId"`
	ArtifactID        string      `json:"artifactId"`
	Version           int64       `json:"version"`
	UpdatedAt         *time.Time  `json:"updatedAt"`
	SourceID          pgtype.UUID `json:"sourceId"`
	BriefID           pgtype.UUID `json:"briefId"`
	AnalysisID        pgtype.UUID `json:"analysisId"`
	DirectionSetID    pgtype.UUID `json:"directionSetId"`
	DirectionID       *string     `json:"directionId"`
	OutlineID         pgtype.UUID `json:"outlineId"`
	ApprovedOutlineID pgtype.UUID `json:"approvedOutlineId"`
}

type job struct {
	ID                   string       `json:"id"`
	ProjectID            string       `json:"projectId"`
	ArtifactID           string       `json:"artifactId"`
	Kind                 string       `json:"kind"`
	Status               string       `json:"status"`
	IdempotencyKey       string       `json:"idempotencyKey"`
	BaseWorkspaceVersion int64        `json:"baseWorkspaceVersion"`
	InputRefs            jobInputRefs `json:"inputRefs"`
	Result               *jobResult   `json:"result"`
	Error                *JobError    `json:"error"`
	ProviderMode         string       `json:"providerMode"`
	CreatedAt            time.Time    `json:"createdAt"`
	UpdatedAt            time.Time    `json:"updatedAt"`
}

type jobInputRefs struct {
	SourceID       string `json:"sourceId,omitempty"`
	BriefID        string `json:"briefId,omitempty"`
	AnalysisID     string `json:"analysisId,omitempty"`
	DirectionSetID string `json:"directionSetId,omitempty"`
	DirectionID    string `json:"directionId,omitempty"`
}

type jobResult struct {
	ResourceType string `json:"resourceType"`
	ID           string `json:"id"`
}

type JobError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

type capability struct {
	Enabled          bool     `json:"enabled"`
	SchemaVersion    int      `json:"schemaVersion"`
	SourceKinds      []string `json:"sourceKinds"`
	MaxPages         int      `json:"maxPages"`
	TextProviderMode string   `json:"textProviderMode"`
}

func newID() pgtype.UUID {
	var bytes [16]byte
	rand.Read(bytes[:])
	bytes[6] = bytes[6]&0x0f | 0x40
	bytes[8] = bytes[8]&0x3f | 0x80
	return pgtype.UUID{Bytes: bytes, Valid: true}
}

func parseID(value string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	ok := len(value) == 36 && id.Scan(value) == nil && id.Bytes != [16]byte{}
	return id, ok
}

func identityFor(s scope, id pgtype.UUID) snapshotIdentity {
	return snapshotIdentity{id.String(), s.project.String(), s.artifact.String(), time.Now().UTC()}
}

func workspaceFromRow(row dbgen.PlanningWorkspace) workspace {
	w := workspace{
		ProjectID: row.ProjectID.String(), ArtifactID: row.ArtifactID.String(), Version: row.Version,
		SourceID: row.SourceID, BriefID: row.BriefID, AnalysisID: row.AnalysisID,
		DirectionSetID: row.DirectionSetID, OutlineID: row.OutlineID, ApprovedOutlineID: row.ApprovedOutlineID,
	}
	if row.UpdatedAt.Valid {
		updated := row.UpdatedAt.Time.UTC()
		w.UpdatedAt = &updated
	}
	if row.DirectionID.Valid {
		w.DirectionID = &row.DirectionID.String
	}
	return w
}

func jobFromRow(row dbgen.PlanningJob) (job, error) {
	j := job{
		ID: row.ID.String(), ProjectID: row.ProjectID.String(), ArtifactID: row.ArtifactID.String(),
		Kind: row.Kind, Status: row.Status, IdempotencyKey: row.IdempotencyKey.String(),
		BaseWorkspaceVersion: row.BaseWorkspaceVersion, ProviderMode: row.ProviderMode,
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	var refs jobInputRefs
	if row.SourceID.Valid {
		refs.SourceID = row.SourceID.String()
	}
	if row.BriefID.Valid {
		refs.BriefID = row.BriefID.String()
	}
	if row.AnalysisID.Valid {
		refs.AnalysisID = row.AnalysisID.String()
	}
	if row.DirectionSetID.Valid {
		refs.DirectionSetID = row.DirectionSetID.String()
	}
	if row.DirectionID.Valid {
		refs.DirectionID = row.DirectionID.String
	}
	j.InputRefs = refs
	if row.ResultID.Valid {
		j.Result = &jobResult{ResourceType: row.ResultType.String, ID: row.ResultID.String()}
	}
	if len(row.Error) > 0 {
		if err := json.Unmarshal(row.Error, &j.Error); err != nil {
			return job{}, fmt.Errorf("read planning job error: %w", err)
		}
	}
	return j, nil
}
