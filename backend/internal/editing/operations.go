package editing

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

const textField = "text"

type EditOperation struct {
	Type     string  `json:"type"`
	TargetID string  `json:"targetId"`
	Text     *string `json:"text"`
}

type EditRequest struct {
	BaseRevision int32           `json:"baseRevision"`
	TargetID     string          `json:"targetId"`
	Operations   []EditOperation `json:"operations"`
}

type TextDiff struct {
	TargetID string `json:"targetId"`
	Field    string `json:"field"`
	Before   string `json:"before"`
	After    string `json:"after"`
}

var elementID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func (input EditRequest) Validate() error {
	if input.BaseRevision < 1 || !elementID.MatchString(input.TargetID) || len(input.Operations) != 1 {
		return &InvalidDocument{"Expected a positive baseRevision, a targetId and exactly one operation."}
	}
	op := input.Operations[0]
	if op.Type != "replace_text" || op.TargetID != input.TargetID || op.Text == nil {
		return &InvalidDocument{"Only replace_text with explicit text in the selected target scope is supported."}
	}
	if !utf8.ValidString(*op.Text) || strings.ContainsRune(*op.Text, 0) || utf8.RuneCountInString(*op.Text) > 5000 {
		return &InvalidDocument{"Text must be valid Unicode, contain no NUL, and have at most 5000 code points."}
	}
	return nil
}

// ApplyToSpec is pure: input and every non-target field are preserved.
// It is also used to validate provider proposals without committing anything.
func ApplyToSpec(current Spec, input EditRequest) (Spec, TextDiff, error) {
	if err := input.Validate(); err != nil {
		return Spec{}, TextDiff{}, err
	}
	if input.BaseRevision != current.Revision {
		return Spec{}, TextDiff{}, &Conflict{current.Revision}
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return Spec{}, TextDiff{}, err
	}
	next, err := Parse(raw)
	if err != nil {
		return Spec{}, TextDiff{}, err
	}
	for _, element := range next.Elements {
		if element["id"] != input.TargetID {
			continue
		}
		if element["kind"] != "text" || element["locks"].(map[string]any)["content"] == true {
			return Spec{}, TextDiff{}, &InvalidDocument{"Selected target must be an unlocked text element."}
		}
		diff := TextDiff{input.TargetID, textField, element[textField].(string), *input.Operations[0].Text}
		element[textField] = diff.After
		return next, diff, nil
	}
	return Spec{}, TextDiff{}, &InvalidDocument{"Selected text target does not exist."}
}

func (s *Service) ApplyOperations(ctx context.Context, owner, project pgtype.UUID, input EditRequest) (json.RawMessage, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	return s.commit(ctx, owner, project, input.BaseRevision, func(current Spec) (Spec, error) {
		next, _, err := ApplyToSpec(current, input)
		return next, err
	})
}
