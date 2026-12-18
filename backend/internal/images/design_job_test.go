package images

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"infocraft.local/api/internal/images/imagebilling"
	"infocraft.local/api/internal/layouts"
	"infocraft.local/api/internal/promptpipeline"
)

type unavailableDesignAnalyzer struct{ calls int }

func TestMCPIllustrationOnlyPreservesPreparedPrompt(t *testing.T) {
	job := &Job{
		Kind: JobKindGenerate, Prompt: "A separate panoramic illustration without labels.",
		IllustrationOnly: true, ProviderRequestKey: "mcp-fixture", Size: "1280x544",
		Selection: layouts.Selection{LayoutID: "linear-progression", VariantID: "process"},
	}
	got, err := prepareImageRequest(context.Background(), nil, job)
	if err != nil || !got.IllustrationOnly || !got.Compiled || got.Prompt != job.ProviderPrompt(job.Prompt) ||
		got.Size != job.Size || got.IdempotencyKey != job.ProviderRequestKey {
		t.Fatalf("MCP illustration prompt changed during Studio preparation: %+v, %v", got, err)
	}
}

func TestPosterJobsPreserveCopyAndSkipDesignReanalysis(t *testing.T) {
	for _, tc := range []struct{ name, locale, style string }{
		{"legacy", "", ""}, {"legacy styled", "", "storybook-watercolor"},
		{"studio", "vi", ""}, {"studio styled", "vi", "storybook-watercolor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, worker, vault, platform, params := byokSetup(t)
			analyzer := &unavailableDesignAnalyzer{}
			svc.SetDesignCache(promptpipeline.NewDesignCache(nil, analyzer))
			var fixture bytes.Buffer
			if err := png.Encode(&fixture, image.NewRGBA(image.Rect(0, 0, 50, 50))); err != nil {
				t.Fatal(err)
			}
			params.Prompt = "InfoCraft text-free background v1\n{\"title\":\"Góc vườn ban mai\"}\nReserve x 8–40%, y 10–28%."
			params.DesignLocale, params.StyleID = tc.locale, tc.style
			params.LayoutID, params.VariantID = "linear-progression", "process"
			var sent []GenerateRequest
			svc.SetImageBilling(vault, map[imagebilling.Provider]BYOKExecutor{
				imagebilling.OpenAI: func(_ context.Context, _ string, req GenerateRequest, _ string) (ImageResult, error) {
					sent = append(sent, req)
					return ImageResult{ImageBytes: fixture.Bytes(), MIMEType: "image/png"}, nil
				},
			}, true)
			ctx := context.Background()
			job, err := svc.GenerateImageAdvanced(ctx, params)
			if err != nil {
				t.Fatal(err)
			}
			if worked, err := worker.ProcessOne(ctx); err != nil || !worked {
				t.Fatalf("worker: worked=%v, err=%v", worked, err)
			}
			saved, err := repo.GetJobByIDAndOwner(ctx, job.ID, params.OwnerID)
			if err != nil || saved.Status != "succeeded" || saved.Prompt != params.Prompt || saved.Selection != params.Selection {
				t.Fatalf("job did not preserve the original poster and selection: %+v, %v", saved, err)
			}
			replay, err := svc.GenerateImageAdvanced(ctx, params)
			if err != nil || replay.ID != job.ID || len(sent) != 1 || analyzer.calls != 0 || platform.calls != 0 {
				t.Fatalf("replay %v, images %d, analyses %d, platform calls %d", err, len(sent), analyzer.calls, platform.calls)
			}
			request := sent[0]
			if !request.Compiled || request.Styled != (tc.style != "") ||
				!strings.Contains(request.Prompt, "Never draw letters") || !strings.Contains(request.Prompt, "Góc vườn ban mai") ||
				!strings.Contains(request.Prompt, "Reserve x 8–40%") || strings.Contains(request.Prompt, "Text Placement:") ||
				strings.Contains(request.Prompt, "## Typography") || strings.Contains(request.Prompt, "transparent washes") != (tc.style != "") {
				t.Errorf("incorrect dispatched prompt: %s", request.Prompt)
			}
		})
	}
}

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
