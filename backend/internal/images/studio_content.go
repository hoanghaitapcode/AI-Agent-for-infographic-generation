package images

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
)

const (
	actionImport = "import"
	modeGuided   = "guided"
)

type studioContent struct {
	pool         *pgxpool.Pool
	editor       *GeminiEnhancer
	mock, styles bool
}
type contentSnapshot struct {
	Version  int64        `json:"version"`
	Input    contentInput `json:"input"`
	Draft    contentDraft `json:"draft"`
	Approved bool         `json:"approved"`
}

func (s contentSnapshot) respond(w http.ResponseWriter) {
	httpapi.JSON(w, 200, struct {
		contentSnapshot
		Target   int               `json:"targetCharacters"`
		Range    copyRange         `json:"suggestedCharacters"`
		Warnings []quantityWarning `json:"quantityWarnings,omitempty"`
	}{s, s.Input.copyTarget(), s.Input.suggestedCopy(), s.quantityWarnings()})
}

type contentScope struct{ owner, project, artifact string }

// ConfigureStudio initializes the content shared by web requests and billing quotes.
func (h *Handler) ConfigureStudio(pool *pgxpool.Pool, editor *GeminiEnhancer, mock bool) {
	h.studio = studioContent{pool, editor, mock, !h.DisableStyles}
}

func (s studioContent) routes(r chi.Router) {
	const base = "/projects/{id}/artifacts/{artifactId}/content"
	r.Get(base, s.handle("read"))
	r.Post(base+"/plans", s.handle("plans"))
	r.Post(base+"/analyze", s.handle("analyze"))
	r.Post(base+"/import", s.handle(actionImport))
	r.Put(base, s.handle("save"))
	r.Post(base+"/approve", s.handle("approve"))
}

func (s studioContent) load(ctx context.Context, key contentScope) (contentSnapshot, error) {
	var snap contentSnapshot
	if s.pool == nil {
		return snap, errors.New("no content store")
	}
	row, err := dbgen.New(s.pool).GetStudioContent(ctx, dbgen.GetStudioContentParams{
		OwnerID: key.owner, ProjectID: key.project, ArtifactID: key.artifact,
	})
	if err != nil {
		return snap, err
	}
	snap.Version, snap.Approved = row.Version, row.Approved
	if err = json.Unmarshal(row.Input, &snap.Input); err != nil {
		return snap, err
	}
	err = json.Unmarshal(row.Draft, &snap.Draft)
	return snap, err
}

func (s studioContent) store(ctx context.Context, k contentScope, snap *contentSnapshot) error {
	// Compare versions in the write itself. Never hold a transaction open across Gemini.
	input, err := json.Marshal(snap.Input)
	if err != nil {
		return err
	}
	draft, err := json.Marshal(snap.Draft)
	if err != nil {
		return err
	}
	snap.Version, err = dbgen.New(s.pool).StoreStudioContent(ctx, dbgen.StoreStudioContentParams{
		OwnerID: k.owner, ProjectID: k.project, ArtifactID: k.artifact,
		ExpectedVersion: snap.Version, Input: input, Draft: draft, Approved: snap.Approved,
	})
	return err
}

func staleContent(w http.ResponseWriter) {
	httpapi.Error(w, 409, "content_changed", "Content changed. Reopen the current draft and approve it again.")
}

// Reject parallel analysis for the same artifact in this API process, before
// reading the snapshot. The database version still guards concurrent edits.
var activeAnalyses sync.Map

func claimAnalysis(k contentScope) bool {
	_, busy := activeAnalyses.LoadOrStore(k, struct{}{})
	return !busy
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
		if action == "analyze" {
			if !claimAnalysis(key) {
				httpapi.Error(w, 409, "analysis_busy", "Content analysis already in progress.")
				return
			}
			defer activeAnalyses.Delete(key)
		}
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
			snap.respond(w)
			return
		}
		s.updateContent(w, r, key, action, snap)
	}
}

type studioRequest struct {
	Version int64 `json:"version"`
	Options struct {
		layouts.Selection
		Size string `json:"size"`
	} `json:"options"`
	Input contentInput `json:"input"`
	Draft contentDraft `json:"draft"`
}

func (s studioContent) updateContent(w http.ResponseWriter, r *http.Request, key contentScope, action string, snap contentSnapshot) {
	ctx := r.Context()
	var req studioRequest
	if !httpapi.Decode(w, r, &req) {
		return
	}
	if req.Version != snap.Version {
		staleContent(w)
		return
	}
	if action == "plans" {
		s.previewPlans(w, req, snap)
		return
	}
	if action == "analyze" || action == actionImport {
		if !s.prepareDraft(ctx, w, &snap, req.Input, action) {
			return
		}
	} else {
		if snap.Version == 0 {
			staleContent(w)
			return
		}
		snap.Draft = snap.Draft.reviewed(req.Draft)
	}
	snap.Approved = action == "approve"
	if !snap.Draft.valid(snap.Input, action != "save") {
		if snap.Input.Manual && action == actionImport {
			httpapi.Error(w, 422, "import_too_large", "Check the text. Import at most 10 groups and 48 items.")
			return
		}
		httpapi.Error(w, 422, "invalid_draft", "Check the title, item lengths and source excerpts.")
		return
	}
	err := s.store(ctx, key, &snap)
	if errors.Is(err, pgx.ErrNoRows) {
		staleContent(w)
		return
	}
	if err != nil {
		httpapi.Error(w, 503, "content_unavailable", "Cannot save draft.")
		return
	}
	snap.respond(w)
}

func (s studioContent) previewPlans(w http.ResponseWriter, req studioRequest, snap contentSnapshot) {
	if snap.Version == 0 {
		staleContent(w)
		return
	}
	options := req.Options
	aspect := imageAspectRatio(options.Size)
	if !options.Valid() || (!s.styles && options.StyleID != "") || options.Size != "" && aspect == "" {
		httpapi.Error(w, 400, "invalid_request", "Invalid design.")
		return
	}
	_, in := snap.planInput(aspect)
	httpapi.JSON(w, 200, designplanner.Preview(in, s.styles, options.Selection))
}

func (s studioContent) prepareDraft(ctx context.Context, w http.ResponseWriter, snap *contentSnapshot, in contentInput, action string) bool {
	var err error

	in.Manual = action == actionImport || in.SourceOnly
	in.Audience = strings.TrimSpace(in.Audience)
	in.Goal = strings.TrimSpace(in.Goal)
	in.Prompt = strings.TrimSpace(in.Prompt)
	in.Source = strings.TrimSpace(in.Source)
	if !in.valid() {
		httpapi.Error(w, 400, "invalid_input", "Enter a topic or source and select the output language.")
		return false
	}
	if snap.Version > 0 && in == snap.Input {
		snap.respond(w)
		return false
	}
	snap.Input = in
	if in.Manual {
		snap.Draft = importCopy(in)
	} else if s.mock {
		snap.Draft = mockContent(in)
	} else {
		snap.Draft, err = s.editor.analyzeContent(ctx, in)
	}
	if err != nil {
		httpapi.Error(w, 502, "analysis_failed", "No valid draft returned. Retry or refine the source.")
		return false
	}
	return true
}
