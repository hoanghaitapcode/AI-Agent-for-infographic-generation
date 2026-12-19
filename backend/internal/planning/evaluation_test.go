package planning

import "testing"

func TestContentEvaluationQuick(t *testing.T) {
	for _, c := range []struct{ prompt, decision string }{
		{"Bóng đá", "clarify"},
		{"Câu lạc bộ Real Madrid", "enrich"},
		{"Bước 1: Rửa tay. Bước 2: Lau khô. Bước 3: Đeo găng.", "proceed"},
		{"Real Madrid. Chỉ dùng thông tin tôi cung cấp.", "source-only"},
	} {
		t.Run(c.prompt, func(t *testing.T) {
			input := AnalysisInput{SourceID: newID().String(), SourceText: c.prompt, Content: &ContentOptions{Prompt: c.prompt, Locale: "vi", OutputLanguage: "vi"}}
			result, _, err := Analyze(t.Context(), MockAnalysisProvider{}, input, nil)
			if err != nil || result.Evaluation == nil || result.Evaluation.Decision != c.decision {
				t.Fatalf("%+v %v", result.Evaluation, err)
			}
		})
	}
}
