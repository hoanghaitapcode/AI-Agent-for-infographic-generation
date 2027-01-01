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

// BYOKEditExecutor receives a fixed source and a resolver for authenticated
// status checks after submission. The resolver must never be used to resubmit.
type BYOKEditExecutor func(ctx context.Context, apiKey string, req GenerateRequest, providerRequestKey string, source []byte, mime string, pollKey func(context.Context) (string, error)) (ImageResult, error)

type imageBillingExecutors struct {
	generate BYOKExecutor
	edit     BYOKEditExecutor
}

type imageBillingConfig struct {
	acceptNew bool
	vault     ImageBillingVault
	executors map[imagebilling.Provider]imageBillingExecutors
}

func (s *Service) SetImageBilling(vault ImageBillingVault, executors map[imagebilling.Provider]BYOKExecutor, acceptNew bool) {
	s.SetImageBillingWithEdit(vault, executors, nil, acceptNew)
}

func (s *Service) SetImageBillingWithEdit(vault ImageBillingVault, generation map[imagebilling.Provider]BYOKExecutor, edits map[imagebilling.Provider]BYOKEditExecutor, acceptNew bool) {
	config := imageBillingConfig{
		acceptNew: acceptNew,
		vault:     vault,
		executors: make(map[imagebilling.Provider]imageBillingExecutors),
	}
	for _, provider := range []imagebilling.Provider{imagebilling.GPTi2, imagebilling.OpenAI, imagebilling.Gemini} {
		if generate, edit := generation[provider], edits[provider]; generate != nil || edit != nil {
			config.executors[provider] = imageBillingExecutors{generate: generate, edit: edit}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.imageBilling = config
}

func (s *Service) ImageBillingProviders() []imagebilling.Provider {
	return s.imageBillingProviders(JobKindGenerate)
}

func (s *Service) ImageEditBillingProviders() []imagebilling.Provider {
	return s.imageBillingProviders(JobKindEdit)
}

func platformEditAvailable(worker *JobWorker, mode string) bool {
	if worker == nil || mode == modeUnavailable {
		return false
	}
	_, ok := worker.executor.(EditExecutor)
	return ok
}

func (s *Service) PlatformEditAvailable() bool {
	mode := s.ProviderMode()
	s.mu.Lock()
	defer s.mu.Unlock()
	return platformEditAvailable(s.worker, mode)
}

func (s *Service) imageBillingProviders(kind string) []imagebilling.Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.imageBilling.acceptNew || s.imageBilling.vault == nil || s.worker == nil {
		return nil
	}
	out := make([]imagebilling.Provider, 0, len(s.imageBilling.executors))
	for provider, executor := range s.imageBilling.executors {
		if executor.supports(kind) {
			out = append(out, provider)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (e imageBillingExecutors) supports(kind string) bool {
	switch kind {
	case "", JobKindGenerate:
		return e.generate != nil
	case JobKindEdit:
		return e.edit != nil
	default:
		return false
	}
}

func (s *Service) billingExecution(provider imagebilling.Provider) (ImageBillingVault, imageBillingExecutors, *JobWorker, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.imageBilling.vault, s.imageBilling.executors[provider], s.worker, s.imageBilling.acceptNew
}

func (s *Service) validateNewBilling(ctx context.Context, ownerID string, billing imagebilling.Selection) error {
	if billing.Source != imagebilling.User {
		if s.ProviderMode() == modeUnavailable || s.adapter == nil {
			return ErrProviderUnavailable
		}
		return nil
	}
	return s.validateNewPersonalBilling(ctx, ownerID, billing, JobKindGenerate)
}

func (s *Service) validateNewPersonalBilling(ctx context.Context, ownerID string, billing imagebilling.Selection, kind string) error {
	if ownerID == "" {
		return ErrProjectNotFound
	}
	vault, executor, worker, acceptNew := s.billingExecution(billing.Provider)
	if !acceptNew || vault == nil || !executor.supports(kind) || worker == nil {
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

func (s *Service) executeBYOK(ctx context.Context, job *Job, req GenerateRequest, source []byte, mime string) (ImageResult, error) {
	billing, err := imagebilling.Normalize(&job.billing)
	if err != nil || job.billingInvalid || billing.Source != imagebilling.User || job.billingOwnerID == "" {
		return ImageResult{}, safeBYOKFailure(CodeProviderUnavailable)
	}
	vault, executor, _, _ := s.billingExecution(billing.Provider)
	if vault == nil || !executor.supports(job.Kind) {
		return ImageResult{}, safeBYOKFailure(CodeProviderUnavailable)
	}
	resolve := func(ctx context.Context) (string, error) {
		if !s.repo.VerifyProjectOwner(ctx, job.ProjectID, job.billingOwnerID) {
			return "", safeBYOKFailure("image_credential_not_found")
		}
		key, err := vault.Resolve(ctx, job.billingOwnerID, credentials.Provider(billing.Provider), billing.CredentialID)
		if errors.Is(err, credentials.ErrNotFound) {
			return "", safeBYOKFailure("image_credential_not_found")
		}
		if err != nil || key == "" || ctx.Err() != nil {
			return "", safeBYOKFailure(CodeProviderUnavailable)
		}
		return key, nil
	}
	apiKey, err := resolve(ctx)
	if err != nil {
		return ImageResult{}, err
	}
	var result ImageResult
	if job.Kind == JobKindEdit {
		result, err = executor.edit(ctx, apiKey, req, job.ProviderRequestKey, source, mime, resolve)
	} else {
		result, err = executor.generate(ctx, apiKey, req, job.ProviderRequestKey)
	}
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
		CodeProviderUnavailable:       "The selected image provider is unavailable.",
		"image_credential_not_found":  "The selected image credential is unavailable.",
		CodeProviderOutcomeUnknown:    "The provider outcome is unknown. Do not automatically resend.",
		"invalid_api_key":             "The provider rejected the selected API key.",
		"insufficient_balance":        "The provider reports insufficient balance.",
		"rate_limit_exceeded":         "The provider rejected the request due to a rate limit.",
		"content_policy_violation":    "The provider declined the image request.",
		"invalid_request":             "The selected provider did not accept the request.",
		"invalid_size":                "The selected provider does not support this image size.",
		"invalid_quality":             "The selected provider does not support this image quality.",
		CodeInvalidSourceImage:        "The source image is invalid or exceeds the edit limit.",
		codeSourceImageUnavailable:    "The source image could not be loaded.",
		"provider_no_image":           "The provider did not return an image.",
		"invalid_image":               "The provider returned an invalid image.",
		CodeInvalidImageData:          "The provider result could not be decoded or downloaded. The request may already have been charged.",
		"provider_response_too_large": "The provider result exceeded the permitted size.",
	}
	if code == "cancelled" || code == "provider_config_invalid" {
		code = CodeProviderUnavailable
	}
	message, ok := messages[code]
	if !ok {
		// A timeout or unrecognized downstream error after invocation is
		// ambiguous. A provider may already have charged the account.
		code = CodeProviderOutcomeUnknown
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

// PersonalImageEditExecutor uses shared provider defaults for prompt-based
// edits. GPTi2-specific size and quality are not sent to OpenAI or Gemini.
func PersonalImageEditExecutor(adapter byokprovider.Adapter) BYOKEditExecutor {
	if adapter == nil {
		return nil
	}
	return func(ctx context.Context, key string, req GenerateRequest, _ string, source []byte, mime string, _ func(context.Context) (string, error)) (ImageResult, error) {
		result, err := adapter.Edit(ctx, key, byokprovider.Options{Prompt: req.Prompt, EditMask: req.EditMask, EditReferences: req.EditReferences}, byokprovider.Image{Bytes: source, MIME: mime})
		return ImageResult{ImageBytes: result.Bytes, MIMEType: result.MIME}, err
	}
}

func computeGenerationFingerprint(projectID string, input NormalizedGenerationInput) string {
	// JSON encodes field boundaries; no delimiter collision in multilingual
	// prompts or user-controlled IDs. Only credential identity is included.
	encoded, _ := json.Marshal(struct {
		Operation, ProjectID, ArtifactID, TargetID, Prompt string
		StyleID                                            string `json:"styleId,omitempty"`
		LayoutID                                           string `json:"layoutId,omitempty"`
		VariantID                                          string `json:"variantId,omitempty"`
		BaseRevision                                       int64
		IllustrationOnly                                   bool `json:"illustrationOnly,omitempty"`
		Size, Quality, BillingOwnerID                      string
		Billing                                            imagebilling.Selection
		Design                                             *generationDesign `json:"generationDesign,omitempty"`
	}{
		StyleID: input.StyleID, LayoutID: input.LayoutID, VariantID: input.VariantID, Operation: "generate_image", ProjectID: projectID, ArtifactID: input.ArtifactID,
		TargetID: input.TargetID, Prompt: input.Prompt, BaseRevision: input.BaseRevision,
		IllustrationOnly: input.IllustrationOnly, Size: input.Size, Quality: input.Quality, BillingOwnerID: input.billingOwnerID, Billing: input.billing, Design: input.design,
	})
	hash := sha256.Sum256(encoded)
	return generationFingerprintPrefix + hex.EncodeToString(hash[:])
}
