package planning

import (
	"net/http"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/platform/httpapi"
)

func (s *Service) batchRoutes(r chi.Router) {
	r.Get("/generation-batches", s.scoped(s.listBatchesHandler))
	r.Post("/generation-batches", s.scoped(s.startBatchHandler))
	r.Get("/generation-batches/{resourceId}", s.scoped(s.batchHandler))
	r.Post("/generation-batches/{resourceId}/controls", s.scoped(s.controlBatchHandler))
	r.Post("/generation-batches/{resourceId}/pages/{pageId}/apply", s.scoped(s.applyPageHandler))
}

func batchID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	id, ok := parseID(chi.URLParam(r, "resourceId"))
	if !ok {
		respondProblem(w, r, invalidRequest("Invalid batch ID."))
	}
	return id, ok
}

func (s *Service) startBatchHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	f := readFields(w, r, "approvedOutlineId", "contentHash", "baseWorkspaceVersion", "idempotencyKey", "imageBilling", "styleId", "design", "settings", "providerMode")
	input := batchInput{OutlineID: f.uuid("approvedOutlineId", false), Version: f.version()}
	f.read("contentHash", &input.ContentHash, false)
	if _, ok := f.values["styleId"]; ok {
		f.read("styleId", &input.StyleID, false)
	}
	if _, present := f.values["imageBilling"]; present {
		var selection imagebilling.Selection
		f.read("imageBilling", &selection, false)
		input.ImageBilling = &selection
	}
	if f.err == nil && (f.values["design"] != nil || f.values["settings"] != nil) {
		if f.values["styleId"] != nil || f.values["imageBilling"] == nil {
			f.err = invalidRequest("Use design.styleId and explicit imageBilling for Guided generation.")
		}
		if f.err == nil {
			f.err = parseFields(f.values["design"], "layoutId", "variantId", "styleId").err
		}
		if f.err == nil {
			f.err = parseFields(f.values["settings"], "aspectRatio", "resolution", "quality").err
		}
		f.read("design", &input.Design, false)
		f.read("settings", &input.Settings, false)
		if f.err == nil {
			input.StyleID = input.Design.StyleID
		}
	}
	if _, present := f.values["providerMode"]; present {
		f.read("providerMode", &input.ProviderMode, false)
		if f.err == nil && input.Design == nil {
			f.err = invalidRequest("providerMode requires a Guided design.")
		}
	}
	key := f.uuid("idempotencyKey", false)
	if f.err == nil && (input.ContentHash == "" || utf8.RuneCountInString(input.ContentHash) > 128) {
		f.err = invalidRequest("Invalid content hash.")
	}
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	value, err := s.startBatch(r.Context(), sc, key, input)
	respondValue(w, r, http.StatusAccepted, "batch", value, err)
}

func (s *Service) batchHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	id, ok := batchID(w, r)
	if !ok {
		return
	}
	value, err := s.getBatch(r.Context(), sc, id)
	respondValue(w, r, http.StatusOK, "batch", value, err)
}

func (s *Service) listBatchesHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	limit := 1
	if query := r.URL.Query(); query.Has("limit") {
		var err error
		if limit, err = strconv.Atoi(query.Get("limit")); err != nil || limit < 1 || limit > 20 {
			respondProblem(w, r, invalidRequest("Limit must be 1–20."))
			return
		}
	}
	items, err := s.listBatches(r.Context(), sc, int32(limit))
	respondValue(w, r, http.StatusOK, "items", items, err)
}

func (s *Service) controlBatchHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	id, ok := batchID(w, r)
	if !ok {
		return
	}
	f := readFields(w, r, "action", "pageId", "idempotencyKey")
	input := batchControl{BatchID: id}
	f.read("action", &input.Action, false)
	var pageID *string
	f.read("pageId", &pageID, true)
	key := f.uuid("idempotencyKey", false)
	if f.err == nil {
		retry := input.Action == "retry_page"
		switch {
		case !slices.Contains([]string{"pause", "resume", "retry_page", "abandon"}, input.Action):
			f.err = invalidRequest("Unknown batch action.")
		case retry != (pageID != nil) || (retry && !localIDPattern.MatchString(*pageID)):
			f.err = invalidRequest("pageId is required for retry_page and must be null otherwise.")
		case retry:
			input.PageID = *pageID
		}
	}
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	value, err := s.controlBatch(r.Context(), sc, key, input)
	respondValue(w, r, http.StatusOK, "batch", value, err)
}

func (s *Service) applyPageHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	id, ok := batchID(w, r)
	if !ok {
		return
	}
	pageID := chi.URLParam(r, "pageId")
	f := readFields(w, r, "baseRevision", "idempotencyKey")
	var baseRevision int32
	f.read("baseRevision", &baseRevision, false)
	key := f.uuid("idempotencyKey", false)
	if f.err == nil && (baseRevision < 1 || !localIDPattern.MatchString(pageID)) {
		f.err = invalidRequest("Invalid page ID or base revision.")
	}
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	batch, document, err := s.applyPage(r.Context(), sc, id, pageID, key, baseRevision)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{"batch": batch, "document": document})
}
