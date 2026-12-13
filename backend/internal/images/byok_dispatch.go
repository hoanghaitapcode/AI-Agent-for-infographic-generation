package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"infocraft.local/api/internal/images/byokprovider"
	"infocraft.local/api/internal/images/credentials"
	"infocraft.local/api/internal/images/imagebilling"
)

var ErrImageCredentialNotFound = errors.New("image credential not found")

const (
	generationFingerprintPrefix = "v2:"
	privateProviderPrefix       = "byok_"
)

// ImageBillingVault is the narrow execution dependency of the image service.
// Validate authorizes a selection without returning a plaintext key; Resolve
// checks owner/provider/revocation again and decrypts at execution time.
type ImageBillingVault interface {
	Validate(ctx context.Context, ownerID string, provider credentials.Provider, credentialID string) error
	Resolve(ctx context.Context, ownerID string, provider credentials.Provider, credentialID string) (string, error)
}

// BYOKExecutor receives the account's API key for this one execution only.
// providerRequestKey is the separate, non-secret operation identifier.
type BYOKExecutor func(ctx context.Context, apiKey string, req GenerateRequest, providerRequestKey string) (ImageResult, error)

type imageBillingConfig struct {
	acceptNew bool
	vault     ImageBillingVault
	executors map[imagebilling.Provider]BYOKExecutor
}

func (s *Service) SetImageBilling(vault ImageBillingVault, executors map[imagebilling.Provider]BYOKExecutor, acceptNew bool) {
	config := imageBillingConfig{
		acceptNew: acceptNew,
		vault:     vault,
		executors: make(map[imagebilling.Provider]BYOKExecutor, len(executors)),
	}
	for provider, executor := range executors {
		_, err := imagebilling.Normalize(&imagebilling.Selection{Source: imagebilling.User, Provider: provider, CredentialID: "capability"})
		if err == nil && executor != nil {
			config.executors[provider] = executor
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.imageBilling = config
}

func (s *Service) ImageBillingProviders() []imagebilling.Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.imageBilling.acceptNew || s.imageBilling.vault == nil || s.worker == nil {
		return nil
	}
	out := make([]imagebilling.Provider, 0, len(s.imageBilling.executors))
	for provider := range s.imageBilling.executors {
		out = append(out, provider)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (s *Service) billingExecution(provider imagebilling.Provider) (ImageBillingVault, BYOKExecutor, *JobWorker, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.imageBilling.vault, s.imageBilling.executors[provider], s.worker, s.imageBilling.acceptNew
}

func (s *Service) validateNewBilling(ctx context.Context, ownerID string, billing imagebilling.Selection) error {
	if billing.Source != imagebilling.User {
		if s.ProviderMode() == "unavailable" || s.adapter == nil {
			return ErrProviderUnavailable
		}
		return nil
	}
	if ownerID == "" {
		return ErrProjectNotFound
	}
	vault, execute, worker, acceptNew := s.billingExecution(billing.Provider)
	if !acceptNew || vault == nil || execute == nil || worker == nil {
		return ErrProviderUnavailable
	}
	if err := vault.Validate(ctx, ownerID, credentials.Provider(billing.Provider), billing.CredentialID); err != nil {
		if errors.Is(err, credentials.ErrNotFound) {
			return ErrImageCredentialNotFound
		}
		return ErrProviderUnavailable
	}
	return nil
}

func (j *Job) isBYOK() bool {
	return j.billing.Source == imagebilling.User || j.billingOwnerID != "" || j.billingInvalid
}

func (s *Service) executeBYOK(ctx context.Context, job *Job, req GenerateRequest) (ImageResult, error) {
	billing, err := imagebilling.Normalize(&job.billing)
	if err != nil || job.billingInvalid || billing.Source != imagebilling.User || job.billingOwnerID == "" {
		return ImageResult{}, safeBYOKFailure("provider_unavailable")
	}
	if !s.repo.VerifyProjectOwner(ctx, job.ProjectID, job.billingOwnerID) {
		return ImageResult{}, safeBYOKFailure("image_credential_not_found")
	}
	vault, execute, _, _ := s.billingExecution(billing.Provider)
	if vault == nil || execute == nil {
		return ImageResult{}, safeBYOKFailure("provider_unavailable")
	}
	apiKey, err := vault.Resolve(ctx, job.billingOwnerID, credentials.Provider(billing.Provider), billing.CredentialID)
	if err != nil {
		if errors.Is(err, credentials.ErrNotFound) {
			return ImageResult{}, safeBYOKFailure("image_credential_not_found")
		}
		return ImageResult{}, safeBYOKFailure("provider_unavailable")
	}
	if ctx.Err() != nil {
		return ImageResult{}, safeBYOKFailure("provider_unavailable")
	}
	result, err := execute(ctx, apiKey, req, job.ProviderRequestKey)
	if err == nil {
		// The worker only needs our internal job ID and staged bytes after
		// success. Do not persist or expose an untrusted upstream identifier.
		result.ProviderJobID = ""
		return result, nil
	}
	var classified *ClassifiedError
	if errors.As(err, &classified) && classified != nil {
		return ImageResult{}, safeBYOKFailure(classified.Code)
	}
	return ImageResult{}, safeBYOKFailure(string(byokprovider.Code(err)))
}

func safeBYOKFailure(code string) *ClassifiedError {
	// Only these stable values may reach a customer's job/error JSON.
	messages := map[string]string{
		"provider_unavailable":        "The selected image provider is unavailable.",
		"image_credential_not_found":  "The selected image credential is unavailable.",
		"provider_outcome_unknown":    "The provider outcome is unknown. Do not automatically resend.",
		"invalid_api_key":             "The provider rejected the selected API key.",
		"insufficient_balance":        "The provider reports insufficient balance.",
		"rate_limit_exceeded":         "The provider rejected the request due to a rate limit.",
		"content_policy_violation":    "The provider declined the image request.",
		"invalid_request":             "The selected provider did not accept the request.",
		"invalid_size":                "The selected provider does not support this image size.",
		"invalid_quality":             "The selected provider does not support this image quality.",
		"provider_no_image":           "The provider did not return an image.",
		"invalid_image":               "The provider returned an invalid image.",
		"provider_response_too_large": "The provider result exceeded the permitted size.",
	}
	if code == "cancelled" || code == "provider_config_invalid" {
		code = "provider_unavailable"
	}
	message, ok := messages[code]
	if !ok {
		// A timeout or unrecognized downstream error after invocation is
		// ambiguous. A provider may already have charged the account.
		code = "provider_outcome_unknown"
		message = messages[code]
	}
	return &ClassifiedError{Code: code, Message: message}
}

func OpenAIImageBillingExecutor(adapter byokprovider.Adapter) BYOKExecutor {
	if adapter == nil {
		return nil
	}
	return func(ctx context.Context, key string, req GenerateRequest, _ string) (ImageResult, error) {
		result, err := adapter.Generate(ctx, key, byokprovider.Options{Prompt: req.Prompt, Size: req.Size, Quality: req.Quality})
		return ImageResult{ImageBytes: result.Bytes, MIMEType: result.MIME}, err
	}
}

// GeminiImageBillingExecutor uses the configured model's default image sizes
// in M1. Width × height and quality are not Gemini Interactions parameters.
func GeminiImageBillingExecutor(adapter byokprovider.Adapter) BYOKExecutor {
	if adapter == nil {
		return nil
	}
	return func(ctx context.Context, key string, req GenerateRequest, _ string) (ImageResult, error) {
		if req.Size != "" || req.Quality != "" {
			return ImageResult{}, safeBYOKFailure("invalid_request")
		}
		result, err := adapter.Generate(ctx, key, byokprovider.Options{Prompt: req.Prompt})
		return ImageResult{ImageBytes: result.Bytes, MIMEType: result.MIME}, err
	}
}

func computeGenerationFingerprint(projectID string, input NormalizedGenerationInput) string {
	// JSON encodes field boundaries; no delimiter collision in multilingual
	// prompts or user-controlled IDs. Only credential identity is included.
	encoded, _ := json.Marshal(struct {
		Operation, ProjectID, ArtifactID, TargetID, Prompt string
		LayoutID                                           string `json:"layoutId,omitempty"`
		VariantID                                          string `json:"variantId,omitempty"`
		BaseRevision                                       int64
		Size, Quality, BillingOwnerID                      string
		Billing                                            imagebilling.Selection
	}{
		LayoutID: input.LayoutID, VariantID: input.VariantID, Operation: "generate_image", ProjectID: projectID, ArtifactID: input.ArtifactID,
		TargetID: input.TargetID, Prompt: input.Prompt, BaseRevision: input.BaseRevision,
		Size: input.Size, Quality: input.Quality, BillingOwnerID: input.billingOwnerID, Billing: input.billing,
	})
	hash := sha256.Sum256(encoded)
	return generationFingerprintPrefix + hex.EncodeToString(hash[:])
}
