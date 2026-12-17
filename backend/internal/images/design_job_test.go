package images

import (
	"context"
	"errors"
	"strings"
	"testing"

	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/promptpipeline"
)

type unavailableDesignAnalyzer struct{ calls int }

func (a *unavailableDesignAnalyzer) Analyze(context.Context, promptpipeline.Input) (promptpipeline.Design, error) {
	a.calls++
	return promptpipeline.Design{}, promptpipeline.ErrAnalysisUnavailable
}

func TestDesignAnalysisFailsBeforePrivateImageDispatch(t *testing.T) {
	svc, repo, worker, vault, platform, params := byokSetup(t)
	analyzer := &unavailableDesignAnalyzer{}
	svc.SetDesignCache(promptpipeline.NewDesignCache(nil, analyzer))
	personal := 0
	svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
		imagebilling.OpenAI: func(context.Context, string, GenerateRequest, string) (ImageResult, error) {
			personal++
			return ImageResult{}, errors.New("unexpected image provider dispatch")
		},
	}, true)
	ctx := context.Background()
	params.DesignLocale = "vi"
	original, err := svc.GenerateImageAdvanced(ctx, params)
	if err != nil || original == nil || original.Status != "queued" || analyzer.calls != 0 {
		t.Fatalf("reservation must not call text or image: %v", err)
	}
	duplicate, err := svc.GenerateImageAdvanced(ctx, params)
	if err != nil || duplicate == nil || duplicate.ID != original.ID || len(repo.AllJobs()) != 1 {
		t.Fatalf("double-click created another job: %v", err)
	}
	if worked, err := worker.ProcessOne(ctx); err != nil || !worked {
		t.Fatalf("worker: worked=%v, err=%v", worked, err)
	}
	job, err := repo.GetJobByIDAndOwner(ctx, original.ID, params.OwnerID)
	if err != nil || job.Status != "failed" || job.ErrorCode == nil || *job.ErrorCode != "design_analysis_unavailable" ||
		analyzer.calls != 1 || personal != 0 || platform.calls != 0 || vault.resolutions != 0 || !job.Retryable {
		t.Fatalf("analysis did not fail closed: error %v; image calls personal=%d platform=%d", err, personal, platform.calls)
	}
}

func TestCompiledApprovedPageSkipsTextAnalysisAndPreservesLabels(t *testing.T) {
	svc := NewService(nil, nil, nil)
	unavailable := &unavailableDesignAnalyzer{}
	svc.SetDesignCache(promptpipeline.NewDesignCache(nil, unavailable))
	job := &Job{
		Kind: JobKindGenerate,
		design: &generationDesign{Version: promptpipeline.CompilerVersion, OwnerID: "owner", Approved: &promptpipeline.PromptDesign{
			StructuredContent: promptpipeline.StructuredContent{
				Language: "vi", TextMode: "standard", Title: "Nội dung đã duyệt",
				Sections: []promptpipeline.Section{{ID: "s1", Heading: "Kết quả", Content: "Đã thu gom 125 kg."}},
			},
		}},
	}
	request, err := prepareImageRequest(context.Background(), svc, job)
	if err != nil || !request.Compiled || unavailable.calls != 0 || !strings.Contains(request.Prompt, "Đã thu gom 125 kg.") {
		t.Fatalf("approved snapshot was not used verbatim: %v", err)
	}
}

func TestCompiledPromptChecksBytesAndCharactersBeforeProvider(t *testing.T) {
	for _, tc := range []struct {
		provider imagebilling.Provider
		source   string
		want     string
	}{
		{imagebilling.OpenAI, strings.Repeat("ạ", 20_000), ""},
		{imagebilling.OpenAI, strings.Repeat("a", 32_001), "design_prompt_too_long"},
		{imagebilling.OpenAI, strings.Repeat("ạ", 22_000), "design_prompt_too_long"},
		{imagebilling.Gemini, strings.Repeat("ạ", 22_000), "design_prompt_too_long"},
	} {
		job := &Job{billing: imagebilling.Selection{Provider: tc.provider}}
		if got := compiledPromptError(job, tc.source); got != tc.want {
			t.Errorf("provider %s, bytes %d: got %q want %q", tc.provider, len(tc.source), got, tc.want)
		}
	}
}
