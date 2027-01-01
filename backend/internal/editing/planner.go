package editing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"infocraft.local/api/internal/platform/textprovider"
)

type ProposalRequest struct {
	BaseRevision int32  `json:"baseRevision"`
	TargetID     string `json:"targetId"`
	Instruction  string `json:"instruction"`
}

type EditProposal struct {
	EditRequest
	Diff           TextDiff `json:"diff"`
	ProviderSource string   `json:"providerSource"`
}

type PlannerError struct {
	Status        int
	Code, Message string
}

func (e *PlannerError) Error() string { return e.Message }

func planError(status int, code, message string) error { return &PlannerError{status, code, message} }

func (s *Service) ProposeEdit(ctx context.Context, owner, project pgtype.UUID, input ProposalRequest, provider textprovider.Provider) (*EditProposal, error) {
	if input.BaseRevision < 1 || !elementID.MatchString(input.TargetID) ||
		!utf8.ValidString(input.Instruction) || strings.TrimSpace(input.Instruction) == "" ||
		strings.ContainsRune(input.Instruction, 0) || utf8.RuneCountInString(input.Instruction) > 2000 {
		return nil, planError(422, "invalid_instruction", "Provide a target, positive revision and instruction of 1–2000 Unicode code points.")
	}
	raw, err := s.Get(ctx, owner, project)
	if err != nil {
		return nil, err
	}
	current, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	return planOnSpec(ctx, current, input, provider)
}

func planOnSpec(ctx context.Context, current Spec, input ProposalRequest, provider textprovider.Provider) (*EditProposal, error) {
	if current.Revision != input.BaseRevision {
		return nil, &Conflict{current.Revision}
	}
	// Validate target/kind/locks before spending a provider call.
	var before string
	for _, element := range current.Elements {
		if element["id"] == input.TargetID && element["kind"] == "text" {
			before = element[textField].(string)
		}
	}
	validation := EditRequest{input.BaseRevision, input.TargetID, []EditOperation{{"replace_text", input.TargetID, &before}}}
	if _, _, err := ApplyToSpec(current, validation); err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, planError(503, "provider_unavailable", "Text provider is not configured.")
	}
	providerCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := provider.Complete(providerCtx, textprovider.Request{Instruction: input.Instruction, TargetID: input.TargetID, CurrentText: before})
	if err != nil || providerCtx.Err() != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(providerCtx.Err(), context.DeadlineExceeded) {
			return nil, planError(504, "provider_timeout", "Text provider timed out. The document was not changed.")
		}
		if errors.Is(err, context.Canceled) || errors.Is(providerCtx.Err(), context.Canceled) {
			return nil, context.Canceled
		}
		return nil, planError(502, "provider_failed", "Text provider failed. The document was not changed.")
	}
	if len(output) > 65536 || !utf8.Valid(output) {
		return nil, planError(502, "invalid_provider_output", "Text provider returned invalid output.")
	}
	var result struct {
		Operations    []EditOperation `json:"operations"`
		Clarification string          `json:"clarification"`
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return nil, planError(502, "invalid_provider_output", "Text provider returned invalid output.")
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return nil, planError(502, "invalid_provider_output", "Text provider returned extra output.")
	}
	if result.Clarification != "" && len(result.Operations) == 0 {
		// Do not echo arbitrary provider messages/markup to the client.
		return nil, planError(422, "clarification_required", "Please specify a text change for the selected title. Layout, images and multiple targets are outside this scope.")
	}
	if result.Clarification != "" {
		return nil, planError(502, "invalid_provider_output", "Text provider returned conflicting output.")
	}
	request := EditRequest{input.BaseRevision, input.TargetID, result.Operations}
	_, diff, err := ApplyToSpec(current, request)
	if err != nil {
		return nil, planError(502, "invalid_provider_output", "Text provider returned an invalid or out-of-scope operation.")
	}
	return &EditProposal{EditRequest: request, Diff: diff, ProviderSource: provider.Source()}, nil
}
