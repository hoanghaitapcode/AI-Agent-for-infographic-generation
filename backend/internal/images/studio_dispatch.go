package images

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"infocraft.local/api/internal/platform/httpapi"
	"infocraft.local/api/internal/promptpipeline"
)

func (s studioContent) prepare(w http.ResponseWriter, ctx context.Context, k contentScope, req GenerateImageReq) *promptpipeline.PromptDesign {
	invalid := func() *promptpipeline.PromptDesign {
		httpapi.Error(w, 400, "design_content_invalid", "Invalid Studio request.")
		return nil
	}
	if k.artifact == "" || (req.ContentMode == "guided" && req.AnalysisID != "") {
		return invalid()
	}
	aspect := imageAspectRatio(req.Size)
	switch req.ContentMode {
	case "quick":
		if req.ContentVersion != 0 || promptpipeline.ValidateInput(promptpipeline.Input{Prompt: req.Prompt, Locale: req.Locale}) != nil {
			return invalid()
		}
		if aspect == "" {
			aspect = "provider default"
		}
		return &promptpipeline.PromptDesign{StudioPrompt: fmt.Sprintf("Create one finished infographic. Use concise, legible copy in %s unless the request specifies another language. Preserve names and numbers. Avoid unsupported claims. Canvas: %s.\n%s\n%s\nUser request:\n%s", req.Locale, aspect, req.LayoutGuidance(), req.StyleGuidance(), req.Prompt)}
	case "guided":
		snap, err := s.load(ctx, k)
		if err != nil {
			httpapi.Error(w, 503, "content_unavailable", "Cannot read approved content.")
			return nil
		}
		expected := snap.Input.Prompt
		if expected == "" {
			expected = snap.Draft.Title
		}
		if !snap.Approved || req.ContentVersion != snap.Version || strings.TrimSpace(expected) != strings.TrimSpace(req.Prompt) {
			staleContent(w)
			return nil
		}
		prompt, err := promptpipeline.CompilePrompt(req.Selection, aspect, snap.design())
		if err != nil {
			return invalid()
		}
		return &promptpipeline.PromptDesign{StudioPrompt: prompt, ContentVersion: snap.Version}
	default:
		return invalid()
	}
}

// Whitelist visible copy. Evidence, source text, omissions and notes stay in Studio.
func (s contentSnapshot) design() promptpipeline.PromptDesign {
	d := s.Draft
	content := promptpipeline.StructuredContent{Title: d.Title, Language: s.Input.Language, TextMode: "standard"}
	if s.Input.SourceOnly {
		content.Language = "original source language"
	}
	header := promptpipeline.Section{ID: "hero", VisualDescription: d.Hero}
	if d.Subtitle != "" {
		header.TextLabels = []string{d.Subtitle}
	}
	content.Sections = []promptpipeline.Section{header}
	for _, group := range d.Sections {
		if group.Excluded {
			continue
		}
		part := promptpipeline.Section{ID: fmt.Sprintf("group%d", len(content.Sections)), Heading: group.Heading, VisualDescription: group.Kind + " " + group.Visual}
		for _, item := range group.Items {
			if item.Excluded {
				continue
			}
			part.TextLabels = append(part.TextLabels, item.Label)
			if item.Description != "" {
				part.TextLabels = append(part.TextLabels, item.Description)
			}
		}
		if len(part.TextLabels) > 0 || len(group.Items) == 0 && part.Heading != "" {
			content.Sections = append(content.Sections, part)
		}
	}
	return promptpipeline.PromptDesign{StructuredContent: content, DesignContext: "Audience: " + d.Audience + ". Purpose: " + d.Goal}
}
