package images

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"infocraft.local/api/internal/designplanner"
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
		design, in := snap.planInput(aspect)
		plan := designplanner.Compose(in, req.Selection)
		design.Contract = plan.Contract(in.Intent)
		prompt, err := promptpipeline.CompilePrompt(req.Selection, aspect, design)
		if err != nil {
			return invalid()
		}
		return &promptpipeline.PromptDesign{StudioPrompt: prompt, ContentVersion: snap.Version}
	default:
		return invalid()
	}
}

// Whitelist visible copy. Evidence, source text, omissions and notes stay in Studio.
func (s contentSnapshot) planInput(aspect string) (promptpipeline.PromptDesign, designplanner.Input) {
	d := s.Draft
	content := promptpipeline.StructuredContent{Title: d.Title, Language: s.Input.Language, TextMode: "standard"}
	if s.Input.SourceOnly || s.Input.Manual {
		content.Language = "original source language"
	}
	in := designplanner.Input{Aspect: aspect, Header: utf8.RuneCountInString(d.Title), Hero: d.Hero != ""}
	in.Title = in.Header
	if d.Subtitle != "" {
		in.Header += 1 + utf8.RuneCountInString(d.Subtitle)
	}
	in.Intent = designplanner.ContentIntent("", "", "", "")
	if d.Intent != nil {
		in.Intent = *d.Intent
	}
	header := promptpipeline.Section{ID: "hero"}
	if in.Intent.Hero != "none" {
		header.VisualDescription = d.Hero
	}
	if d.Subtitle != "" {
		header.TextLabels = []string{d.Subtitle}
	}
	content.Sections = []promptpipeline.Section{header}
	for _, group := range d.Sections {
		if group.Excluded {
			continue
		}
		part := promptpipeline.Section{ID: fmt.Sprintf("group%d", len(content.Sections)), Heading: group.Heading, VisualDescription: group.Visual}
		count, longest, descriptions := 0, 0, 0
		var paired []int
		for _, item := range group.Items {
			if item.Excluded {
				continue
			}
			count++
			longest = max(longest, utf8.RuneCountInString(strings.TrimSpace(item.Label+" "+item.Description)))
			part.TextLabels = append(part.TextLabels, item.Label)
			if item.Description != "" {
				descriptions++
				paired = append(paired, len(part.TextLabels))
				part.TextLabels = append(part.TextLabels, item.Description)
			}
		}
		if len(part.TextLabels) > 0 || len(group.Items) == 0 && part.Heading != "" {
			body := strings.Join(part.TextLabels, " ")
			in.Numeric = in.Numeric || hasMetric(body)
			chars := 0
			var lines []int
			for _, line := range append([]string{part.Heading}, part.TextLabels...) {
				if line != "" {
					lines = append(lines, utf8.RuneCountInString(line))
				}
			}
			if part.Heading != "" {
				chars += 1 + utf8.RuneCountInString(part.Heading)
			}
			if body != "" {
				chars += 1 + utf8.RuneCountInString(body)
			}
			in.Groups = append(in.Groups, designplanner.Group{Lines: lines, Kind: group.Kind, Relationship: group.Relationship, PairStarts: paired, Priority: group.Priority, Items: count, Characters: chars, LongestItem: longest, Descriptions: descriptions})
			content.Sections = append(content.Sections, part)
		}
	}
	// Derive illustration placement in code, only after counting visible copy.
	if d.Hero == "" && in.Intent.Hero != "none" {
		in.Hero = len(in.Groups) > 0
		if in.Hero && designplanner.Analyze(in).Density == "light" {
			in.Intent.Hero = "large"
		}
	}
	return promptpipeline.PromptDesign{StructuredContent: content, DesignContext: "Audience: " + d.Audience + ". Purpose: " + d.Goal}, in
}

// Require a numeric measure, not just a digit from a product or a version.
var metric = regexp.MustCompile(`(?i)(?:^|[^\pL\pN.])(?:[$€£₫]\s*\d+|\d+(?:[.,]\d+)*\s*(?:%|₫|[$€£]|(?:usd|vnd|đồng|triệu|tỷ|người|hồ sơ|lượt|khách|đơn hàng|sản phẩm|giờ|phút|giây|ngày|tháng|năm|users?|orders?|sales|hours?|days?|seconds?|kg|km|gb|mb|ms|million|billion)(?:$|[^\pL\pN])))`)

func hasMetric(s string) bool { return metric.MatchString(s) }
