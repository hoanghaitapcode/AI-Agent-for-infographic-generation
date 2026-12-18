package httpserver

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"infocraft.local/api/internal/images"
	"infocraft.local/api/internal/images/byokprovider"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
	imgprovider "infocraft.local/api/internal/images/provider"
	"infocraft.local/api/internal/platform/config"
)

// configureImageBilling never enables personal billing against an in-memory
// store. Configuration errors keep the existing platform path untouched.
func configureImageBilling(pool *pgxpool.Pool, cfg config.RuntimeConfig, svc *images.Service) *credentials.Vault {
	if pool == nil || cfg.ImageCredentialKeyVersion == "" {
		return nil
	}
	vault, err := credentials.NewVault(credentials.NewPostgresStore(pool), cfg.ImageCredentialKeyVersion, cfg.ImageCredentialKeys)
	if err != nil {
		slog.Warn("Image credentials are not enabled: invalid vault configuration")
		return nil
	}
	executors := map[imagebilling.Provider]images.BYOKExecutor{
		imagebilling.GPTi2: privateGPTi2Executor(cfg),
	}
	edits := map[imagebilling.Provider]images.BYOKEditExecutor{
		imagebilling.GPTi2: privateGPTi2EditExecutor(cfg),
	}
	if cfg.OpenAIImageModel != "" {
		if adapter, err := byokprovider.NewOpenAI(cfg.OpenAIImageModel, "", nil); err == nil {
			executors[imagebilling.OpenAI] = images.OpenAIImageBillingExecutor(adapter)
			edits[imagebilling.OpenAI] = images.PersonalImageEditExecutor(adapter)
		}
	}
	if cfg.GeminiImageModel != "" {
		if adapter, err := byokprovider.NewGemini(cfg.GeminiImageModel, "", nil); err == nil {
			executors[imagebilling.Gemini] = images.GeminiImageBillingExecutor(adapter)
			edits[imagebilling.Gemini] = images.PersonalImageEditExecutor(adapter)
		}
	}
	svc.SetImageBillingWithEdit(vault, executors, edits, cfg.ImageBYOKEnabled)
	return vault
}

func privateGPTi2Executor(cfg config.RuntimeConfig) images.BYOKExecutor {
	// Do not close over the entire runtime configuration or any system API key.
	base, model, size, quality := cfg.GPTI2BaseURL, cfg.GPTI2Model, cfg.GPTI2Size, cfg.GPTI2Quality
	resultOrigins := append([]string(nil), cfg.GPTI2ResultOrigins...)
	return func(ctx context.Context, key string, req images.GenerateRequest, dedupe string) (images.ImageResult, error) {
		adapter := imgprovider.NewPersonalGPTi2Adapter(imgprovider.Config{
			APIKey: key, BaseURL: base, Model: model, Size: size, Quality: quality, ResultOrigins: resultOrigins,
		})
		res, err := adapter.Execute(ctx, req, dedupe)
		if err == nil {
			return res, nil
		}
		code := "provider_outcome_unknown"
		var typed *images.ClassifiedError
		if errors.As(err, &typed) {
			switch typed.Code {
			case "invalid_api_key", "rate_limit_exceeded", "insufficient_balance", "invalid_size",
				"invalid_quality", "content_policy_violation", "invalid_image_data", "invalid_request":
				code = typed.Code
			}
		}
		return images.ImageResult{}, &images.ClassifiedError{Code: code, Message: code}
	}
}

func privateGPTi2EditExecutor(cfg config.RuntimeConfig) images.BYOKEditExecutor {
	base, model, size, quality := cfg.GPTI2BaseURL, cfg.GPTI2Model, cfg.GPTI2Size, cfg.GPTI2Quality
	resultOrigins := append([]string(nil), cfg.GPTI2ResultOrigins...)
	return func(ctx context.Context, key string, req images.GenerateRequest, dedupe string, source []byte, mime string, pollKey func(context.Context) (string, error)) (images.ImageResult, error) {
		adapter := imgprovider.NewPersonalGPTi2Adapter(imgprovider.Config{
			APIKey: key, BaseURL: base, Model: model, Size: size, Quality: quality, ResultOrigins: resultOrigins,
		})
		return adapter.EditWithPollKey(ctx, req, dedupe, source, mime, pollKey)
	}
}
