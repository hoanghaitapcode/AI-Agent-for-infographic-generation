package planning

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/platform/dbgen"
	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/promptpipeline"
)

const guidedCatalogVersion = "guided-v1"

func (s *Service) suggestDesignsHandler(w http.ResponseWriter, r *http.Request, sc scope) {
	id, ok := parseID(chi.URLParam(r, "resourceId"))
	if !ok {
		respondProblem(w, r, invalidRequest("Invalid outline ID."))
		return
	}
	f := readFields(w, r, "baseWorkspaceVersion", "contentHash", "locale", "catalogVersion")
	version := f.version()
	var hash, locale, catalog string
	f.read("contentHash", &hash, false)
	f.read("locale", &locale, false)
	f.read("catalogVersion", &catalog, false)
	if f.err != nil {
		respondProblem(w, r, f.err)
		return
	}
	if locale != "vi" && locale != "en" {
		respondProblem(w, r, invalidRequest("Unsupported locale."))
		return
	}
	ctx := r.Context()
	ws, err := s.getWorkspace(ctx, sc)
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	data, err := s.queries.GetPlanningOutline(ctx, dbgen.GetPlanningOutlineParams{ProjectID: sc.project, ArtifactID: sc.artifact, ID: id})
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	var outline Outline
	if err = json.Unmarshal(data, &outline); err != nil {
		respondProblem(w, r, err)
		return
	}
	switch {
	case ws.Version != version:
		err = versionConflict(ws.Version)
	case outline.Status != "approved":
		err = problem(http.StatusUnprocessableEntity, "outline_not_approved", "Approve the outline first.", false)
	case ws.ApprovedOutlineID != id || ws.OutlineID != id || outline.ID != id.String():
		err = problem(http.StatusConflict, "approval_stale", "The approval is no longer active.", false)
	case outline.ContentHash != hash || outline.draftHash() != hash:
		err = problem(http.StatusConflict, "content_hash_mismatch", "The outline content has changed.", false)
	case catalog != guidedCatalogVersion:
		err = problem(http.StatusConflict, "catalog_conflict", "Reload the design catalog.", false)
	}
	if err != nil {
		respondProblem(w, r, err)
		return
	}
	httpapi.JSON(w, http.StatusOK, map[string]any{
		"approvedOutlineId": outline.ID, "baseWorkspaceVersion": version, "contentHash": hash,
		"locale": locale, "catalogVersion": catalog, "recommendations": SuggestGuidedDesigns(outline.Pages, locale),
	})
}

var guidedYear = regexp.MustCompile(`\b(?:1\d{3}|20\d{2})\b`)
var guidedStep = regexp.MustCompile(`(?i)\b(?:steps?|bước|quy trình|process)\b`)
var guidedPercent = regexp.MustCompile(`\d\s*%`)

type guidedContent struct {
	sections, percentages              int
	dialogue, steps, dated, descending bool
}

// Only inspect printable copy, in approved order. Visual notes and removed
// source facts must never make a timeline eligible.
func describeGuidedContent(pages []OutlinePage) guidedContent {
	var c guidedContent
	previous := ""
	read := func(text string) {
		c.steps = c.steps || guidedStep.MatchString(text)
		c.percentages += len(guidedPercent.FindAllString(text, -1))
		for _, year := range guidedYear.FindAllString(text, -1) {
			if previous != "" && year != previous {
				c.dated = true
			}
			if year < previous {
				c.descending = true
			}
			previous = year
		}
	}
	for _, page := range pages {
		read(page.Title)
		c.sections += len(page.Sections)
		for _, section := range page.Sections {
			c.dialogue = c.dialogue || len(section.Dialogues) > 0
			read(section.Heading)
			for _, item := range sectionItems(section) {
				read(item.Text)
			}
		}
	}
	return c
}

// ValidGuidedDesign accepts manual choices outside the recommendation list.
func ValidGuidedDesign(pages []OutlinePage, choice layouts.Selection) bool {
	return describeGuidedContent(pages).accepts(choice)
}

func (c guidedContent) accepts(choice layouts.Selection) bool {
	return choice.StyleID != "" && c.validGenerationDesign(choice)
}

// Manual generation can omit style while keeping the same layout constraints.
func (c guidedContent) validGenerationDesign(choice layouts.Selection) bool {
	return c.sections > 0 && choice.LayoutID != "" && choice.Valid() && (choice.VariantID != "timeline" || c.dated)
}

// SuggestGuidedDesigns ranks one shared design for all pages.
func SuggestGuidedDesigns(pages []OutlinePage, locale string) []promptpipeline.Recommendation {
	c := describeGuidedContent(pages)
	result := make([]promptpipeline.Recommendation, 0, 3)
	seen := map[layouts.Selection]bool{}
	add := func(layout, variant, style, vi, en string) {
		choice := layouts.Selection{LayoutID: layout, VariantID: variant, StyleID: style}
		if len(result) == 3 || seen[choice] || !c.accepts(choice) {
			return
		}
		seen[choice] = true
		reason := fmt.Sprintf("%d pages • %s", len(pages), en)
		if len(pages) == 1 {
			reason = "1 page • " + en
		}
		if locale == "vi" {
			reason = fmt.Sprintf("%d trang • %s", len(pages), vi)
		}
		result = append(result, promptpipeline.Recommendation{LayoutID: layout, VariantID: variant, StyleID: style, Reason: reason})
	}
	if c.dialogue {
		add("comic-strip", "", "storybook-watercolor", "Các khung tranh giữ lời thoại theo thứ tự.", "Panels preserve the order of the dialogue.")
	}
	if c.dated && !c.descending {
		add("linear-progression", "timeline", "aged-academia", "Các năm đã sắp theo thứ tự nên dễ theo dõi trên trục thời gian.", "The years already run in chronological order, ready for a timeline.")
	}
	if c.steps && c.sections > 1 {
		add("linear-progression", "process", "ikea-manual", "Các bước nối tiếp giữ thứ tự đã duyệt.", "Successive steps follow the approved order.")
	}
	if c.percentages >= 2 {
		add("dashboard", "", "technical-schematic", "Các tỷ lệ phần trăm đặt cạnh nhau giúp so sánh nhanh.", "Adjacent percentages are easy to compare.")
	}
	add("bento-grid", "", "craft-handmade", "Mỗi mục có một ô riêng để dễ đọc lướt.", "Separate cards make sections easy to scan.")
	if c.sections > 1 {
		add("hub-spoke", "", "chalkboard", "Tiêu đề ở giữa kết nối các ý trong từng trang.", "Each title anchors its supporting points.")
		add("bento-grid", "", "corporate-memphis", fmt.Sprintf("Các mảng màu giúp phân biệt %d mục.", c.sections), fmt.Sprintf("Color blocks separate the %d sections.", c.sections))
	}
	return result
}
