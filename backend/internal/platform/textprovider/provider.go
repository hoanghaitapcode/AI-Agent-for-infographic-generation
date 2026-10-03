// Package textprovider is the TV1 handoff for structured text planning.
package textprovider

import (
	"context"
	"encoding/json"
	"strings"
)

type Request struct {
	Instruction string
	TargetID    string
	CurrentText string
}

// Complete returns untrusted JSON: {"operations":[...]} or {"clarification":"..."}.
// Adapters must respect ctx. The caller validates every field before use.
type Provider interface {
	Complete(context.Context, Request) (json.RawMessage, error)
	Source() string
}

// LiteralMock supports only an explicit literal command. It is not an LLM.
type LiteralMock struct{}

func (LiteralMock) Source() string { return "mock" }

func (LiteralMock) Complete(ctx context.Context, input Request) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	const prefix = "Đổi tiêu đề thành:"
	command := strings.TrimSpace(input.Instruction)
	if !strings.HasPrefix(command, prefix) {
		return json.Marshal(map[string]string{"clarification": "Mock chỉ hỗ trợ: Đổi tiêu đề thành: <nội dung>. Provider LLM thật đang chờ tích hợp."})
	}
	text := strings.TrimSpace(strings.TrimPrefix(command, prefix))
	return json.Marshal(map[string]any{"operations": []any{map[string]string{
		"type": "replace_text", "targetId": input.TargetID, "text": text,
	}}})
}
