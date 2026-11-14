package planning

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/platform/identity"
)

func (s *Service) Routes(r chi.Router) {
	r.Route("/projects/{id}/artifacts/{artifactId}/planning", func(r chi.Router) {
		r.Get("/workspace", s.scoped(s.workspaceHandler))
		r.Put("/workspace", s.scoped(s.saveWorkspaceHandler))
		r.Post("/sources", s.scoped(s.createSourceHandler))
		r.Get("/sources/{resourceId}", s.scoped(s.snapshotHandler("source")))
		r.Post("/briefs", s.scoped(s.createBriefHandler))
		r.Get("/briefs/{resourceId}", s.scoped(s.snapshotHandler("brief")))
		r.Post("/analysis-jobs", s.scoped(s.enqueueHandler))
		r.Post("/url-import-jobs", s.scoped(s.enqueueUrlImportHandler))
		r.Get("/jobs", s.scoped(s.listJobsHandler))
		r.Get("/jobs/{resourceId}", s.scoped(s.jobHandler))
		r.Get("/analyses/{resourceId}", s.scoped(s.snapshotHandler("analysis")))
		r.Post("/direction-sets", s.scoped(s.createDirectionSetHandler))
		r.Get("/direction-sets/{resourceId}", s.scoped(s.snapshotHandler("directionSet")))
		s.batchRoutes(r)
	})
}

func (s *Service) scoped(next func(http.ResponseWriter, *http.Request, scope)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner, authenticated := identity.UserID(r.Context())
		if !authenticated {
			respondProblem(w, r, problem(http.StatusUnauthorized, "unauthenticated", "Authentication required.", false))
			return
		}
		project, validProject := parseID(chi.URLParam(r, "id"))
		artifact, validArtifact := parseID(chi.URLParam(r, "artifactId"))
		if !validProject || !validArtifact {
			respondProblem(w, r, invalidRequest("Invalid project or artifact ID."))
			return
		}
		next(w, r, scope{owner, project, artifact})
	}
}

func respondProblem(w http.ResponseWriter, r *http.Request, err error) {
	var issue *requestError
	errClass := ""
	switch {
	case errors.As(err, &issue):
	case errors.Is(err, pgx.ErrNoRows):
		issue = problem(http.StatusNotFound, "not_found", "Resource not found.", false)
	default:
		// SQL diagnostics can include rejected field values. Keep logs scoped to the
		// request ID, the matched route template and the error class (SQLSTATE or
		// Go type name) — never raw SQL, user input or query strings.
		errClass = errorClass(err)
		issue = problem(http.StatusInternalServerError, "internal_error", "Unable to complete the planning request.", false)
	}
	// RoutePattern is chi's matched template (no query string, no raw URL).
	route := chi.RouteContext(r.Context()).RoutePattern()
	if route == "" {
		route = "unmatched"
	}
	attrs := []any{
		"requestId", middleware.GetReqID(r.Context()),
		"method", r.Method,
		"route", route,
		"status", issue.status,
		"code", issue.Code,
	}
	if issue.status >= 500 {
		if errClass != "" {
			attrs = append(attrs, "errClass", errClass)
		}
		slog.ErrorContext(r.Context(), "planning request failed", attrs...)
	} else {
		slog.WarnContext(r.Context(), "planning request rejected", attrs...)
	}
	if issue.Code == "planning_limit_reached" {
		w.Header().Set("Retry-After", "2")
	}
	httpapi.JSON(w, issue.status, map[string]any{"error": struct {
		JobError
		RequestID string         `json:"requestId"`
		Details   map[string]any `json:"details,omitempty"`
	}{issue.JobError, middleware.GetReqID(r.Context()), issue.details}})
}

// errorClass reduces an error to a log-safe class: the SQLSTATE for a database
// error, otherwise the Go type name. Messages may embed user-supplied values
// and are never logged.
func errorClass(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return "sqlstate:" + pgErr.Code
	}
	return fmt.Sprintf("%T", err)
}

func invalidRequest(message string) *requestError {
	return problem(http.StatusBadRequest, "invalid_request", message, false)
}

var errInvalidJSON = problem(http.StatusBadRequest, "invalid_json", "Expected one JSON object with known fields.", false)

type requestFields struct {
	values map[string]json.RawMessage
	err    error
}

func parseFields(data []byte, allowed ...string) requestFields {
	if !jsontext.Value(data).IsValid() {
		return requestFields{err: errInvalidJSON}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, _ := dec.Token(); token != json.Delim('{') {
		return requestFields{err: invalidRequest("Expected a JSON object.")}
	}
	values := make(map[string]json.RawMessage, len(allowed))
	for dec.More() {
		token, _ := dec.Token()
		name, _ := token.(string)
		if _, exists := values[name]; exists || !slices.Contains(allowed, name) {
			return requestFields{err: errInvalidJSON}
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return requestFields{err: errInvalidJSON}
		}
		values[name] = value
	}
	return requestFields{values: values}
}

func readFields(w http.ResponseWriter, r *http.Request, allowed ...string) requestFields {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, httpapi.MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return requestFields{err: problem(http.StatusRequestEntityTooLarge, "payload_too_large", "Request exceeds 1 MiB.", false)}
		}
		return requestFields{err: errInvalidJSON}
	}
	return parseFields(data, allowed...)
}

func (f *requestFields) read(name string, dst any, nullable bool) {
	if f.err != nil {
		return
	}
	data := f.values[name]
	if len(data) == 0 || (!nullable && bytes.Equal(data, []byte("null"))) || json.Unmarshal(data, dst) != nil {
		f.err = invalidRequest("Invalid or missing field: " + name + ".")
	}
}

func (f *requestFields) uuid(name string, nullable bool) pgtype.UUID {
	var value *string
	f.read(name, &value, nullable)
	if value == nil || f.err != nil {
		return pgtype.UUID{}
	}
	id, ok := parseID(*value)
	if !ok {
		f.err = invalidRequest("Invalid UUID field: " + name + ".")
	}
	return id
}

func (f *requestFields) version() int64 {
	var version int64
	f.read("baseWorkspaceVersion", &version, false)
	if f.err == nil && (version < 0 || version >= 1<<53) {
		f.err = invalidRequest("Invalid workspace version.")
	}
	return version
}

func (s *Service) workspaceHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	value, err := s.getWorkspace(r.Context(), sc)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"workspace": value, "articlePlanning": s.capability(), "generationBatch": s.batchCapability()})
}

var localDirectionID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func (s *Service) saveWorkspaceHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "baseWorkspaceVersion", "sourceId", "briefId", "analysisId", "directionSetId", "directionId", "idempotencyKey")
	input := workspaceInput{
		Version: f.version(), SourceID: f.uuid("sourceId", true), BriefID: f.uuid("briefId", true),
		AnalysisID: f.uuid("analysisId", true), DirectionSetID: f.uuid("directionSetId", true),
	}
	var direction *string
	f.read("directionId", &direction, true)
	if direction != nil && f.err == nil {
		if !localDirectionID.MatchString(*direction) {
			f.err = invalidRequest("Invalid direction ID.")
		}
		input.DirectionID = pgtype.Text{String: *direction, Valid: true}
	}
	key := f.uuid("idempotencyKey", false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	value, err := s.saveWorkspace(r.Context(), sc, key, input)
	respondValue(w, r, http.StatusOK, "workspace", value, err)
}

func (s *Service) createSourceHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "title", "text", "parentSourceId", "idempotencyKey")
	input := sourceInput{ParentSourceID: f.uuid("parentSourceId", true)}
	f.read("title", &input.Title, false)
	f.read("text", &input.Text, false)
	key := f.uuid("idempotencyKey", false)
	if f.err == nil {
		f.err = validateSource(input)
	}
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	value, err := s.createSource(r.Context(), sc, key, input)
	respondValue(w, r, http.StatusCreated, "source", value, err)
}

func validateSource(input sourceInput) error {
	if len(input.Text) > 512<<10 || utf8.RuneCountInString(input.Text) > 50_000 {
		return problem(http.StatusRequestEntityTooLarge, "source_too_large", "Article exceeds the source limit.", false)
	}
	if strings.TrimSpace(input.Text) == "" || strings.ContainsRune(input.Text, 0) || strings.ContainsRune(input.Title, 0) || utf8.RuneCountInString(input.Title) > 200 {
		return invalidRequest("Enter source text and a title of at most 200 characters.")
	}
	return nil
}

func (s *Service) createBriefHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "content", "idempotencyKey")
	key := f.uuid("idempotencyKey", false)
	var rawContent json.RawMessage
	f.read("content", &rawContent, false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	content, err := decodeBriefContent(rawContent)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	value, err := s.createBrief(r.Context(), sc, key, content)
	respondValue(w, r, http.StatusCreated, "brief", value, err)
}

func decodeBriefContent(data []byte) (briefContent, error) {
	f := parseFields(data, "goal", "audience", "detail", "contentLanguage", "desiredPageCount", "mustKeepNotes")
	var content briefContent
	f.read("goal", &content.Goal, false)
	f.read("audience", &content.Audience, false)
	f.read("detail", &content.Detail, false)
	f.read("contentLanguage", &content.ContentLanguage, false)
	f.read("desiredPageCount", &content.DesiredPageCount, false)
	// Use pointers to detect null elements, which Go would decode as empty strings otherwise.
	var notes []*string
	f.read("mustKeepNotes", &notes, false)
	if f.err != nil {
		return content, f.err
	}
	content.Audience = strings.TrimSpace(content.Audience)
	if !validBriefText(content.Audience) || len(notes) > 10 ||
		!slices.Contains([]string{"summarize", "communicate", "guide"}, content.Goal) ||
		!slices.Contains([]string{"concise", "standard"}, content.Detail) || content.ContentLanguage != "vi" {
		return content, invalidRequest("Invalid brief values.")
	}
	var pageMode string
	var pageCount int
	if json.Unmarshal(content.DesiredPageCount, &pageMode) == nil && pageMode == "auto" {
		content.DesiredPageCount = json.RawMessage(`"auto"`)
	} else if json.Unmarshal(content.DesiredPageCount, &pageCount) == nil && pageCount >= 1 && pageCount <= 5 {
		content.DesiredPageCount = json.RawMessage(strconv.Itoa(pageCount))
	} else {
		return content, invalidRequest("Choose auto or 1–5 pages.")
	}
	content.MustKeepNotes = make([]string, 0, len(notes))
	for _, note := range notes {
		if note == nil || !validBriefText(strings.TrimSpace(*note)) {
			return content, invalidRequest("Each note must contain 1–300 characters.")
		}
		content.MustKeepNotes = append(content.MustKeepNotes, strings.TrimSpace(*note))
	}
	return content, nil
}

func validBriefText(value string) bool {
	return value != "" && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= 300
}

func (s *Service) enqueueHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "sourceId", "briefId", "baseWorkspaceVersion", "idempotencyKey")
	input := analysisJobInput{SourceID: f.uuid("sourceId", false), BriefID: f.uuid("briefId", false), Version: f.version()}
	key := f.uuid("idempotencyKey", false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	value, err := s.enqueueAnalysis(r.Context(), sc, key, input)
	respondValue(w, r, http.StatusAccepted, "job", value, err)
}

// enqueueUrlImportHandler reserves a url_import job. The body carries only the
// address, the displayed workspace version and the idempotency key — no
// client-supplied headers, proxies or fetch options are ever accepted.
func (s *Service) enqueueUrlImportHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "url", "baseWorkspaceVersion", "idempotencyKey")
	var raw string
	f.read("url", &raw, false)
	version := f.version()
	key := f.uuid("idempotencyKey", false)
	var normalized string
	if f.err == nil {
		var err error
		normalized, err = s.normalizeImportURL(raw)
		if err != nil {
			f.err = err
		}
	}
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	value, err := s.enqueueUrlImport(r.Context(), sc, key, urlImportInput{URL: normalized, Version: version})
	respondValue(w, r, http.StatusAccepted, "job", value, err)
}

func (s *Service) snapshotHandler(kind string) func(http.ResponseWriter, *http.Request, scope) {
	return func(w http.ResponseWriter, r *http.Request, sc scope) {
		id, ok := parseID(chi.URLParam(r, "resourceId"))
		if !ok {
			respondProblem(w, r, invalidRequest("Invalid resource ID."))
			return
		}
		ctx := r.Context()
		if err := s.checkScope(ctx, sc); err != nil {
			respondProblem(w, r, err)
			return
		}
		var data []byte
		var err error
		switch kind {
		case "source":
			data, err = s.queries.GetPlanningSource(ctx, dbgen.GetPlanningSourceParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
		case "brief":
			data, err = s.queries.GetPlanningBrief(ctx, dbgen.GetPlanningBriefParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
		case "analysis":
			data, err = s.queries.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
		case "directionSet":
			data, err = s.queries.GetPlanningDirectionSet(ctx, dbgen.GetPlanningDirectionSetParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
		}
		respondValue(w, r, http.StatusOK, kind, json.RawMessage(data), err)
	}
}

func (s *Service) jobHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	id, ok := parseID(chi.URLParam(r, "resourceId"))
	if !ok {
		respondProblem(w, r, invalidRequest("Invalid job ID."))
		return
	}
	if err := s.checkScope(r.Context(), sc); err != nil {
		respondProblem(w, r, err)
		return
	}
	row, err := s.queries.GetPlanningJob(r.Context(), dbgen.GetPlanningJobParams{OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	value, err := jobFromRow(row)
	respondValue(w, r, http.StatusOK, "job", value, err)
}

func (s *Service) listJobsHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	query := r.URL.Query()
	input := dbgen.ListPlanningJobsParams{OwnerID: sc.owner, ProjectID: sc.project, ArtifactID: sc.artifact, PageSize: 20}
	if query.Has("kind") {
		kind := query.Get("kind")
		if !slices.Contains([]string{"analysis", "url_import", "outline"}, kind) {
			respondProblem(w, r, invalidRequest("Invalid job kind."))
			return
		}
		input.Kind = pgtype.Text{String: kind, Valid: true}
	}
	if query.Has("idempotencyKey") {
		key, ok := parseID(query.Get("idempotencyKey"))
		if !ok {
			respondProblem(w, r, invalidRequest("Invalid request key."))
			return
		}
		input.IdempotencyKey = key
	}
	if query.Has("limit") {
		limit, err := strconv.Atoi(query.Get("limit"))
		if err != nil || limit < 1 || limit > 100 {
			respondProblem(w, r, invalidRequest("Limit must be 1–100."))
			return
		}
		input.PageSize = int32(limit)
	}
	if err := s.checkScope(r.Context(), sc); err != nil {
		respondProblem(w, r, err)
		return
	}
	rows, err := s.queries.ListPlanningJobs(r.Context(), input)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	items := make([]job, 0, len(rows))
	for _, row := range rows {
		item, err := jobFromRow(row)
		if err != nil {
			respondProblem(w, r, err)
			return
		}
		items = append(items, item)
	}
	respondValue(w, r, http.StatusOK, "items", items, nil)
}

func respondValue(w http.ResponseWriter, r *http.Request, status int, key string, value any, err error) {
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	httpapi.JSON(w, status, map[string]any{key: value})
}
