package planning

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"net/http"
	"slices"
	"strings"
	"unicode"
)

type Supplement struct {
	SourceID string   `json:"sourceId"`
	Selected []string `json:"selectedUnitIds"`
}
type previewInput struct {
	Supplement
	Count int `json:"pageCount"`
}
type previewResult struct {
	Content     OutlineContent `json:"content"`
	Issues      []Issue        `json:"issues"`
	Suggestions []PrintItem    `json:"suggestions"`
	Duplicates  []string       `json:"duplicates,omitempty"`
}

func (s *Service) previewHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	var input previewInput
	fields := readFields(w, r, "pageCount", "sourceId", "selectedUnitIds")
	for k, dst := range map[string]any{"pageCount": &input.Count, "sourceId": &input.SourceID, "selectedUnitIds": &input.Selected} {
		if fields.values[k] != nil {
			fields.read(k, dst, false)
		}
	}
	if fields.values["pageCount"] != nil && input.Count == 0 {
		fields.err = invalidRequest("Page count must be 1–5.")
	}
	if fields.err != nil {
		respondProblem(w, r, fields.err)
		return
	}
	result, err := s.preview(r.Context(), sc, chi.URLParam(r, "resourceId"), input)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, result)
}
func (s *Service) preview(ctx context.Context, sc scope, id string, in previewInput) (previewResult, error) {
	out := previewResult{Suggestions: []PrintItem{}}
	oid, ok := parseID(id)
	if !ok || in.Count < 0 || in.Count > 5 || in.SourceID == "" && len(in.Selected) > 0 {
		return out, invalidRequest("Invalid preview.")
	}
	ws, err := s.getWorkspace(ctx, sc)
	if err != nil {
		return out, err
	}
	data, err := s.queries.GetPlanningOutline(ctx, dbgen.GetPlanningOutlineParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: oid})
	if err != nil {
		return out, referenceError(err)
	}
	var o Outline
	if json.Unmarshal(data, &o) != nil || o.SchemaVersion != structuredVersion || o.AnalysisID != ws.AnalysisID.String() || ws.OutlineID.Valid && ws.OutlineID != oid {
		return out, errInconsistent
	}
	data, err = s.queries.GetPlanningAnalysis(ctx, dbgen.GetPlanningAnalysisParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: ws.AnalysisID})
	if err != nil {
		return out, referenceError(err)
	}
	var a Analysis
	if err = json.Unmarshal(data, &a); err != nil {
		return out, err
	}
	if in.SourceID != "" {
		out.Suggestions, out.Duplicates, err = applySupplement(ctx, s.queries, sc, &o, in.Supplement)
		if err != nil {
			return out, err
		}
		if len(in.Selected) > 0 {
			out.Content.Supplement = &in.Supplement
		}
	}
	if in.Count != 0 && in.Count != len(o.Pages) {
		var sections []OutlineSection
		for i, p := range o.Pages {
			if i >= in.Count && p.Title != "" {
				return out, invalidRequest("Move page titles before removing these pages.")
			}
			sections = append(sections, p.Sections...)
		}
		o.Pages = distribute(o.Pages, sections, in.Count, "")
		o.PagePlan.Count = in.Count
	}
	out.Content.StructuredMetadata = o.StructuredMetadata
	out.Content.Pages = o.Pages
	out.Content.RequiredUnitIDs = o.RequiredUnitIDs
	out.Content.OmittedUnits = o.OmittedUnits
	out.Content.Repetitions = o.Repetitions
	out.Content.Acknowledgments = o.Acknowledgments
	out.Issues = structuredIssues(a, out.Content)
	return out, nil
}

// Both preview and Save rebuild the selection from a scoped, immutable source.
// Supplied evidence is compared against this trusted copy by validateStructured.
func applySupplement(ctx context.Context, q *dbgen.Queries, sc scope, o *Outline, in Supplement) ([]PrintItem, []string, error) {
	id, ok := parseID(in.SourceID)
	if !ok {
		return nil, nil, errReferences
	}
	raw, err := q.GetPlanningSource(ctx, dbgen.GetPlanningSourceParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
	if err != nil {
		return nil, nil, referenceError(err)
	}
	var src source
	if err = json.Unmarshal(raw, &src); err != nil {
		return nil, nil, err
	}
	selected := map[string]bool{}
	for _, id := range in.Selected {
		selected[id] = true
	}
	seen := map[string]bool{}
	total := 0
	for _, p := range o.Pages {
		total += len(p.Sections)
		for _, s := range p.Sections {
			seen[keyText(s.VisualDescription)] = true
			for _, it := range sectionItems(s) {
				if it.Origin != "ai_enriched" {
					seen[keyText(it.Text)] = true
					for _, ev := range it.Evidence {
						seen[keyText(ev.Quote)] = true
					}
				}
			}
		}
	}
	suggestions := []PrintItem{}
	var duplicates []string
	reported := map[string]bool{}
	text := []rune(src.Text)
	start := 0
	for i, ch := range text {
		if i+1 < len(text) && ch != '\n' && !(strings.ContainsRune(".!?", ch) && unicode.IsSpace(text[i+1])) {
			continue
		}
		lo, hi := start, i+1
		start = hi
		for lo < hi && unicode.IsSpace(text[lo]) {
			lo++
		}
		for hi > lo && unicode.IsSpace(text[hi-1]) {
			hi--
		}
		quote := string(text[lo:hi])
		k := keyText(quote)
		if k == "" || seen[k] {
			if k != "" && !reported[k] {
				duplicates = append(duplicates, quote)
				reported[k] = true
			}
			continue
		}
		seen[k] = true
		uid := fmt.Sprintf("extra-%s-%d", src.ID, lo)
		it := PrintItem{ID: uid, Text: quote, Origin: "source", UnitIDs: []string{uid}, PreservedFactIDs: []string{}, Evidence: []Evidence{{SourceID: src.ID, Start: lo, End: hi, Quote: quote}}}
		suggestions = append(suggestions, it)
		if !selected[uid] {
			continue
		}
		delete(selected, uid)
		if hi-lo > 2000 || total >= MaxSectionsTotal {
			return nil, nil, invalidRequest("Split the supplementary text into shorter sections.")
		}
		if o.PagePlan.Mode != "none" && !slices.ContainsFunc(o.SourceItems, func(old PrintItem) bool { return old.ID == it.ID }) {
			o.SourceItems = append(o.SourceItems, it)
		}
		s := itemSection(it)
		if o.PagePlan.Mode == "none" {
			s.TextLabels = nil
			s.VisualDescription = quote
		}
		for j := range o.Pages {
			p := &o.Pages[j]
			p.Sections = slices.DeleteFunc(p.Sections, func(prev OutlineSection) bool {
				if prev.Origin != "ai_enriched" || prev.Heading != "" || len(prev.TextLabels) != 1 || len(prev.Dialogues) > 0 {
					return false
				}
				return overlapsSource(quote, prev.TextLabels[0].Text)
			})
		}
		last := &o.Pages[len(o.Pages)-1]
		last.Sections = append(last.Sections, s)
		total++
	}
	if len(selected) > 0 {
		return nil, nil, errReferences
	}
	return suggestions, duplicates, nil
}
