package images

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/platform/httpapi"
)

type studioContent struct {
	pool   *pgxpool.Pool
	editor *GeminiEnhancer
	mock   bool
}
type contentSnapshot struct {
	Version  int64        `json:"version"`
	Input    contentInput `json:"input"`
	Draft    contentDraft `json:"draft"`
	Approved bool         `json:"approved"`
}
type contentScope struct{ owner, project, artifact string }

func (h *Handler) ContentRoutes(r chi.Router, pool *pgxpool.Pool, editor *GeminiEnhancer, mock bool) {
	h.studio = studioContent{pool, editor, mock}
	const base = "/projects/{id}/artifacts/{artifactId}/content"
	r.Get(base, h.studio.handle("read"))
	r.Post(base+"/analyze", h.studio.handle("analyze"))
	r.Put(base, h.studio.handle("save"))
	r.Post(base+"/approve", h.studio.handle("approve"))
}

func (s studioContent) load(ctx context.Context, key contentScope) (contentSnapshot, error) {
	var snap contentSnapshot
	if s.pool == nil {
		return snap, errors.New("no content store")
	}
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(c.version,0),COALESCE(c.approved,false),COALESCE(c.input,'{}'),COALESCE(c.draft,'{}')
 FROM documents d JOIN projects p ON p.id=d.project_id
 LEFT JOIN studio_content c ON c.artifact_id=d.id AND c.project_id=p.id AND c.owner_id=p.owner_id
 WHERE p.owner_id=$1 AND p.id=$2 AND d.id=$3`, key.owner, key.project, key.artifact).Scan(&snap.Version, &snap.Approved, &snap.Input, &snap.Draft)
	return snap, err
}

func (s studioContent) store(ctx context.Context, k contentScope, snap *contentSnapshot) error {
	// Never keep a database transaction open across the model call.
	return s.pool.QueryRow(ctx, `INSERT INTO studio_content(owner_id,project_id,artifact_id,version,input,draft,approved)
 SELECT $1,$2,$3,1,$4,$5,$6 WHERE $7::bigint=0 OR EXISTS (
 SELECT 1 FROM studio_content WHERE owner_id=$1 AND project_id=$2 AND artifact_id=$3 AND version=$7)
 ON CONFLICT(owner_id,project_id,artifact_id) DO UPDATE
 SET version=studio_content.version+1,input=excluded.input,draft=excluded.draft,approved=excluded.approved,updated_at=now()
 WHERE studio_content.version=$7 RETURNING version`, k.owner, k.project, k.artifact, snap.Input, snap.Draft, snap.Approved, snap.Version).Scan(&snap.Version)
}

func staleContent(w http.ResponseWriter) {
	httpapi.Error(w, 409, "content_changed", "Content changed. Reopen the current draft and approve it again.")
}
func (s studioContent) handle(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		project, ok := httpapi.UUID(w, chi.URLParam(r, "id"))
		if !ok {
			return
		}
		artifact, ok := httpapi.UUID(w, chi.URLParam(r, "artifactId"))
		if !ok {
			return
		}
		key := contentScope{ownerIDFromContext(r), project.String(), artifact.String()}
		ctx := r.Context()
		snap, err := s.load(ctx, key)
		w.Header().Set("Cache-Control", "no-store")
		if errors.Is(err, pgx.ErrNoRows) {
			httpapi.Error(w, 404, "not_found", "Artifact not found.")
			return
		}
		if err != nil {
			httpapi.Error(w, 503, "content_unavailable", "Cannot read draft.")
			return
		}
		if action == "read" {
			httpapi.JSON(w, 200, snap)
			return
		}
		var req struct {
			Version int64        `json:"version"`
			Input   contentInput `json:"input"`
			Draft   contentDraft `json:"draft"`
		}
		if !httpapi.Decode(w, r, &req) {
			return
		}
		if req.Version != snap.Version {
			staleContent(w)
			return
		}
		if action == "analyze" {
			in := req.Input
			in.Prompt = strings.TrimSpace(in.Prompt)
			in.Source = strings.TrimSpace(in.Source)
			if !in.valid() {
				httpapi.Error(w, 400, "invalid_input", "Enter a topic or source and select the output language.")
				return
			}
			if snap.Version > 0 && in == snap.Input {
				httpapi.JSON(w, 200, snap)
				return
			}
			snap.Input = in
			if s.mock {
				snap.Draft = mockContent(in)
			} else {
				snap.Draft, err = s.editor.analyzeContent(ctx, in)
			}
			if err != nil {
				httpapi.Error(w, 502, "analysis_failed", "No valid draft returned. Retry or refine the source.")
				return
			}
		} else {
			if snap.Version == 0 {
				staleContent(w)
				return
			}
			snap.Draft = req.Draft
		}
		snap.Approved = action == "approve"
		if !snap.Draft.valid(snap.Input, action != "save") {
			httpapi.Error(w, 422, "invalid_draft", "Check the title, item lengths and source excerpts.")
			return
		}
		err = s.store(ctx, key, &snap)
		if errors.Is(err, pgx.ErrNoRows) {
			staleContent(w)
			return
		}
		if err != nil {
			httpapi.Error(w, 503, "content_unavailable", "Cannot save draft.")
			return
		}
		httpapi.JSON(w, 200, snap)
	}
}
