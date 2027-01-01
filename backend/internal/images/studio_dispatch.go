package images

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"infocraft.local/api/internal/billing"
	"infocraft.local/api/internal/designplanner"
	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/promptpipeline"
)

const modeQuick = "quick"

// Replays must not depend on a mutable Studio draft. The request fingerprint
// is checked again by GenerateImageAdvanced before any reservation.
func (h *Handler) prepareSubmission(ctx context.Context, k contentScope, req GenerateImageReq, source *imagebilling.Selection) (*promptpipeline.PromptDesign, error) {
	if key := strings.TrimSpace(req.IdempotencyKey); key != "" && h.service.wallet.Enabled() && (source == nil || source.Source == imagebilling.Platform) && h.service.repo.VerifyProjectOwner(ctx, k.project, k.owner) {
		existing, err := h.service.repo.GetJobByIdempotencyKey(ctx, k.project, key)
		if err == nil && existing != nil && existing.paid != nil {
			if existing.paid.Owner != k.owner || existing.DocumentID != k.artifact || existing.design == nil || existing.design.Approved == nil || existing.design.Approved.ContentVersion != req.ContentVersion || (req.ContentMode == modeQuick) != (req.ContentVersion == 0) || (req.ContentMode != modeQuick && req.ContentMode != modeGuided) {
				return nil, billing.NewError(409, "idempotency_conflict")
			}
			return existing.design.Approved, nil
		}
	}
	return h.studio.prepare(ctx, k, req)
}

func (s studioContent) prepare(ctx context.Context, k contentScope, req GenerateImageReq) (*promptpipeline.PromptDesign, error) {
	invalid := &billing.Error{Status: 400, Code: codeDesignContentInvalid, Message: "Invalid Studio request."}
	if k.artifact == "" || (req.ContentMode == modeGuided && req.AnalysisID != "") {
		return nil, invalid
	}
	aspect := imageAspectRatio(req.Size)
	switch req.ContentMode {
	case modeQuick:
		if req.ContentVersion != 0 || promptpipeline.ValidateInput(promptpipeline.Input{Prompt: req.Prompt, Locale: req.Locale}) != nil {
			return nil, invalid
		}
		if aspect == "" {
			aspect = "provider default"
		}
		return &promptpipeline.PromptDesign{StudioPrompt: fmt.Sprintf("Create one finished infographic. Use concise, legible copy in %s unless the request specifies another language. Preserve names and numbers. Avoid unsupported claims. Canvas: %s.\n%s\n%s\nUser request:\n%s", req.Locale, aspect, req.LayoutGuidance(), req.StyleGuidance(), req.Prompt)}, nil
	case modeGuided:
		snap, err := s.load(ctx, k)
		if err != nil {
			return nil, &billing.Error{Status: 503, Code: "content_unavailable", Message: "Cannot read approved content."}
		}
		expected := snap.Input.Prompt
		if expected == "" {
			expected = snap.Draft.Title
		}
		if !snap.Approved || req.ContentVersion != snap.Version || strings.TrimSpace(expected) != strings.TrimSpace(req.Prompt) {
			return nil, &billing.Error{Status: 409, Code: "content_changed", Message: "Content changed. Reopen the current draft and approve it again."}
		}
		design, in := snap.planInput(aspect)
		plan := designplanner.Compose(in, req.Selection)
		design.Contract = plan.Contract(in.Intent)
		prompt, err := promptpipeline.CompilePrompt(req.Selection, aspect, design)
		if err != nil {
			return nil, invalid
		}
		return &promptpipeline.PromptDesign{StudioPrompt: prompt, ContentVersion: snap.Version}, nil
	default:
		return nil, invalid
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
		appendPlanGroup(&content, &in, group)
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

func appendPlanGroup(content *promptpipeline.StructuredContent, in *designplanner.Input, group contentSection) {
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

// Require a numeric measure, not just a digit from a product or a version.
var metric = regexp.MustCompile(`(?i)(?:^|[^\pL\pN.])(?:[$€£₫]\s*\d+|\d+(?:[.,]\d+)*\s*(?:%|₫|[$€£]|(?:usd|vnd|đồng|triệu|tỷ|người|hồ sơ|lượt|khách|đơn hàng|sản phẩm|giờ|phút|giây|ngày|tháng|năm|users?|orders?|sales|hours?|days?|seconds?|kg|km|gb|mb|ms|million|billion)(?:$|[^\pL\pN])))`)

func hasMetric(s string) bool { return metric.MatchString(s) }
