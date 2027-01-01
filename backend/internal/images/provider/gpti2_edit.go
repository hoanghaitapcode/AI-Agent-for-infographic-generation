package provider

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"infocraft.local/api/internal/images"
)

const (
	unconfirmedEditMessage = "Could not confirm the GPTi2 edit outcome."
	mimePNG                = "image/png"
)

const (
	maxGPTi2EditSourceBytes = 8 << 20
	maxGPTi2EditJSONBytes   = 24 << 20
)

type gpti2EditResponse struct {
	Model    string            `json:"model"`
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	PriceVND *int64            `json:"price_vnd"`
	Expired  bool              `json:"expired"`
	Error    *gpti2ErrorDetail `json:"error"`
	Data     []struct {
		B64JSON string `json:"b64_json"`
		URL     string `json:"url"`
	} `json:"data"`
}

// Edit sends one existing image and an unchanged editing instruction to GPTi2.
func (a *GPTi2Adapter) Edit(ctx context.Context, req images.GenerateRequest, providerKey string, source []byte, sourceMIME string) (images.ImageResult, error) {
	return a.edit(ctx, req, providerKey, source, sourceMIME, nil)
}

// EditWithPollKey rechecks the personal credential before each authenticated
// status poll. Revocation after submission is an unknown paid outcome.
func (a *GPTi2Adapter) EditWithPollKey(ctx context.Context, req images.GenerateRequest, providerKey string, source []byte, sourceMIME string, pollKey func(context.Context) (string, error)) (images.ImageResult, error) {
	return a.edit(ctx, req, providerKey, source, sourceMIME, pollKey)
}

func (a *GPTi2Adapter) edit(ctx context.Context, req images.GenerateRequest, providerKey string, source []byte, sourceMIME string, pollKey func(context.Context) (string, error)) (images.ImageResult, error) {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return images.ImageResult{}, &images.ClassifiedError{Code: images.CodeProviderUnavailable, Message: ErrProviderConfigMissing.Error()}
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return images.ImageResult{}, &images.ClassifiedError{Code: "invalid_request", Message: "An image editing prompt is required."}
	}

	if req.ResumeEditID != "" {
		return a.finishEdit(ctx, req.ResumeEditID, nil, "", pollKey)
	}
	detectedMIME := http.DetectContentType(source)
	extension, supported := gpti2EditImageExtension(detectedMIME)
	if !supported || (sourceMIME != "" && sourceMIME != detectedMIME) {
		return images.ImageResult{}, &images.ClassifiedError{Code: codeInvalidImage, Message: "GPTi2 edits require a PNG, JPEG, or WebP image."}
	}
	if len(source) > maxGPTi2EditSourceBytes {
		return images.ImageResult{}, &images.ClassifiedError{Code: codeImagesTooLarge, Message: "The source image exceeds GPTi2's 8 MiB edit limit."}
	}

	if providerKey == "" {
		providerKey = req.IdempotencyKey
	}
	endpoint := "/images/jobs/edits"
	// The jobs endpoint uses the numbered image instructions from editRegion.
	// GPTi2 documents @n aliases only for synchronous /images/edits.
	baseURL := strings.TrimRight(a.cfg.BaseURL, "/")
	body, contentType, err := a.editForm(req, source, extension, detectedMIME)
	if err != nil {
		return images.ImageResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, a.cfg.Timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+endpoint, body)
	if err != nil {
		return images.ImageResult{}, &images.ClassifiedError{Code: images.CodeProviderUnavailable, Message: "The GPTi2 endpoint is invalid."}
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	if providerKey != "" {
		request.Header.Set("Idempotency-Key", providerKey)
	}
	// The app's job tracks the paid request. A transport failure must not silently submit it again.
	request.GetBody = nil
	client := *a.cfg.HTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := requestGPTi2Edit(&client, request)
	if err != nil {
		return images.ImageResult{}, err
	}
	if response.Status == statusFailed || response.Error != nil {
		return images.ImageResult{}, gpti2EditError(http.StatusOK, response.Error)
	}
	pending := response.Status == statusQueued || response.Status == statusRunning || len(response.Data) == 0
	if err := a.recordEditReceipt(req, response, pending, pollKey != nil); err != nil {
		return images.ImageResult{}, err
	}
	if pending {
		return a.finishEdit(ctx, response.ID, response.PriceVND, response.Model, pollKey)
	}
	if response.Status != "" && response.Status != statusSucceeded {
		return images.ImageResult{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Unconfirmed edit result."}
	}
	actualID := response.ID
	if response.ID == "" && providerKey != "" {
		response.ID = "gpti2-edit-" + providerKey
	}
	result, err := gpti2EditedImage(ctx, &client, baseURL, a.cfg.ResultOrigins, response)
	return editReceipt(result, response, actualID, response.PriceVND, response.Model), err
}

func (a *GPTi2Adapter) recordEditReceipt(req images.GenerateRequest, response gpti2EditResponse, pending, canRefreshKey bool) error {
	if pending || (response.Status == statusSucceeded && response.ID != "") {
		if !validEditID(response.ID) || (a.personalBilling && !canRefreshKey) {
			return &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Missing or invalid GPTi2 edit ID."}
		}
		if req.SaveEditID != nil && req.SaveEditID(response.ID) != nil {
			return &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Could not save the GPTi2 edit ID."}
		}
	}
	if req.OnAccepted != nil {
		if err := req.OnAccepted(response.ID, response.PriceVND); err != nil {
			// If SaveEditID succeeded the worker can recover by polling.
			return &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Could not record the GPTi2 edit receipt."}
		}
	}
	return nil
}

func (a *GPTi2Adapter) editForm(req images.GenerateRequest, source []byte, extension, detectedMIME string) (*bytes.Buffer, string, error) {
	size := req.Size
	if size == "" {
		size = a.cfg.Size
	}
	quality := req.Quality
	if quality == "" {
		quality = a.cfg.Quality
	}

	body := new(bytes.Buffer)
	form := multipart.NewWriter(body)
	buildError := &images.ClassifiedError{Code: images.CodeProviderError, Message: "Could not build the GPTi2 edit request."}
	for _, field := range [][2]string{
		{"model", a.cfg.Model}, {"prompt", req.Prompt}, {"size", size}, {"quality", quality}, {"n", "1"},
	} {
		if err := form.WriteField(field[0], field[1]); err != nil {
			return nil, "", buildError
		}
	}
	partHeaders := make(textproto.MIMEHeader)
	partHeaders.Set("Content-Disposition", "form-data; name=\"image[]\"; filename=\"source."+extension+"\"")
	partHeaders.Set("Content-Type", detectedMIME)
	part, err := form.CreatePart(partHeaders)
	if err != nil {
		return nil, "", buildError
	}
	if _, err = part.Write(source); err != nil {
		return nil, "", buildError
	}
	for i, ref := range req.EditReferences {
		mime := http.DetectContentType(ref)
		ext, ok := gpti2EditImageExtension(mime)
		if !ok || len(ref) > maxGPTi2EditSourceBytes || i >= 7 {
			return nil, "", &images.ClassifiedError{Code: images.CodeInvalidSourceImage, Message: "Invalid GPTi2 reference image."}
		}
		partHeaders.Set("Content-Disposition", fmt.Sprintf(`form-data; name="image[]"; filename="reference-%d.%s"`, i+1, ext))
		partHeaders.Set("Content-Type", mime)
		item, err := form.CreatePart(partHeaders)
		if err != nil {
			return nil, "", buildError
		}
		if _, err = item.Write(ref); err != nil {
			return nil, "", buildError
		}
	}
	if form.Close() != nil {
		return nil, "", buildError
	}

	return body, form.FormDataContentType(), nil
}

func editReceipt(result images.ImageResult, response gpti2EditResponse, actualID string, submitted *int64, model string) images.ImageResult {
	result.ActualProviderJobID = actualID
	if response.Model != "" {
		model = response.Model
	}
	result.ProviderModel = model
	result.SubmittedPriceVND = submitted
	result.FinalPriceVND = response.PriceVND
	result.PriceVND = displayPrice(response.PriceVND, submitted)
	return result
}

func validEditID(id string) bool {
	return id != "" && len(id) <= 200 && strings.IndexFunc(id, invalidJobIDRune) < 0
}

// Polling is also the restart path. Never rebuild or resend the multipart request here.
func (a *GPTi2Adapter) finishEdit(ctx context.Context, id string, submitted *int64, model string, pollKey func(context.Context) (string, error)) (images.ImageResult, error) {
	if !validEditID(id) || (a.personalBilling && pollKey == nil) {
		return images.ImageResult{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Cannot resume GPTi2 edit."}
	}
	ctx, cancel := context.WithTimeout(ctx, a.cfg.Timeout)
	defer cancel()
	client := *a.cfg.HTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	base := strings.TrimRight(a.cfg.BaseURL, "/")
	result, err := a.pollEdit(ctx, &client, base, id, pollKey)
	if err != nil {
		return images.ImageResult{}, err
	}
	edited, err := gpti2EditedImage(ctx, &client, base, a.cfg.ResultOrigins, result)
	return editReceipt(edited, result, id, submitted, model), err
}

func gpti2EditImageExtension(mime string) (string, bool) {
	switch mime {
	case mimePNG:
		return "png", true
	case "image/jpeg":
		return "jpeg", true
	case "image/webp":
		return "webp", true
	default:
		return "", false
	}
}

func (a *GPTi2Adapter) pollEdit(ctx context.Context, client *http.Client, baseURL, id string, pollKey func(context.Context) (string, error)) (gpti2EditResponse, error) {
	endpoint := baseURL + "/images/jobs/" + url.PathEscape(id)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Could not check the GPTi2 edit status."}
		}
		key := a.cfg.APIKey
		if pollKey != nil {
			var err error
			key, err = pollKey(ctx)
			if err != nil || key == "" || ctx.Err() != nil {
				return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: unconfirmedEditMessage}
			}
		}
		request.Header.Set("Authorization", "Bearer "+key)
		response, err := requestGPTi2Edit(client, request)
		if err == nil {
			switch response.Status {
			case statusSucceeded:
				if response.ID != "" && response.ID != id {
					return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Provider returned a different job."}
				}
				response.ID = id
				return response, nil
			case statusFailed:
				return gpti2EditResponse{}, terminalEditFailure(response.Error)
			case statusQueued, statusRunning:
			default:
				return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "GPTi2 returned an unknown edit status."}
			}
		} else {
			var failure *images.ClassifiedError
			if !errors.As(err, &failure) || (failure.Code != images.CodeProviderOutcomeUnknown && !failure.Retryable) {
				return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Could not check the GPTi2 edit status."}
			}
		}
		select {
		case <-ctx.Done():
			return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "The GPTi2 edit did not finish before the status check timed out."}
		case <-ticker.C:
		}
	}
}

func requestGPTi2Edit(client *http.Client, request *http.Request) (gpti2EditResponse, error) {
	response, err := client.Do(request)
	if err != nil {
		return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: unconfirmedEditMessage}
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusAccepted {
		var wire gpti2EditResponse
		_ = json.NewDecoder(io.LimitReader(response.Body, 32<<10)).Decode(&wire)
		return gpti2EditResponse{}, gpti2EditError(response.StatusCode, wire.Error)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxGPTi2EditJSONBytes+1))
	if err != nil {
		return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Could not read the GPTi2 edit response."}
	}
	var wire gpti2EditResponse
	if len(data) > maxGPTi2EditJSONBytes || json.Unmarshal(data, &wire) != nil {
		return gpti2EditResponse{}, &images.ClassifiedError{Code: images.CodeInvalidImageData, Message: "GPTi2 returned an invalid edit response."}
	}
	return wire, nil
}

func gpti2EditError(status int, detail *gpti2ErrorDetail) *images.ClassifiedError {
	code := ""
	if detail != nil {
		code = strings.ToLower(strings.TrimSpace(detail.Code))
		if code == "" {
			code = strings.ToLower(strings.TrimSpace(detail.Type))
		}
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden || code == codeInvalidAPIKey:
		return &images.ClassifiedError{Code: codeInvalidAPIKey, Message: "The GPTi2 API key is invalid."}
	case status == http.StatusPaymentRequired || code == codeInsufficientBalance:
		return &images.ClassifiedError{Code: codeInsufficientBalance, Message: "The GPTi2 account does not have enough balance for this edit."}
	case status == http.StatusTooManyRequests || code == codeTooManyJobs:
		return &images.ClassifiedError{Code: "rate_limit_exceeded", Message: "GPTi2 is busy. Try again later.", Retryable: true}
	case status == http.StatusRequestTimeout || status >= 500 || code == "timeout" || code == "upstream_timeout" || code == images.CodeProviderTimeout:
		return &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: unconfirmedEditMessage}
	}
	switch code {
	case codeContentPolicyViolation, "moderation_blocked":
		return &images.ClassifiedError{Code: codeContentPolicyViolation, Message: "GPTi2 rejected the edit through its content policy."}
	case codeImageTruncated, codeInvalidImage, codeImagesTooLarge:
		return &images.ClassifiedError{Code: code, Message: "GPTi2 could not use the source image."}
	case codeInvalidSize, codeInvalidQuality, codePromptTooLong:
		return &images.ClassifiedError{Code: code, Message: "GPTi2 rejected the edit settings."}
	default:
		// Never log upstream messages, which may contain prompts or credentials.
		slog.Warn("Unclassified GPTi2 edit failure", "httpStatus", status, "hasErrorCode", code != "")
		return &images.ClassifiedError{Code: images.CodeProviderError, Message: "GPTi2 could not complete the edit (HTTP " + fmt.Sprint(status) + ")."}
	}
}

func gpti2EditedImage(ctx context.Context, client *http.Client, baseURL string, resultOrigins []string, response gpti2EditResponse) (images.ImageResult, error) {
	if response.Error != nil {
		return images.ImageResult{}, gpti2EditError(http.StatusBadRequest, response.Error)
	}
	noImage := &images.ClassifiedError{Code: images.CodeInvalidImageData, Message: "GPTi2 did not return a valid edited image."}
	if response.Expired || len(response.Data) == 0 {
		return images.ImageResult{}, noImage
	}
	item := response.Data[0]
	// Apply the same output byte/format constraints as the image worker.
	// Source formats above are the provider's input contract, not this one.
	maxResultBytes := int(images.DefaultLimits().MaxFileBytes)
	var edited []byte
	var err error
	switch {
	case item.B64JSON != "":
		if len(item.B64JSON) > base64.StdEncoding.EncodedLen(maxResultBytes) {
			return images.ImageResult{}, noImage
		}
		edited, err = base64.StdEncoding.DecodeString(item.B64JSON)
	case item.URL != "":
		edited, err = downloadGPTi2ResultImage(ctx, client, baseURL, resultOrigins, item.URL, int64(maxResultBytes))
		if err != nil {
			return images.ImageResult{}, err
		}
	}
	mime := http.DetectContentType(edited)
	if err != nil || (mime != mimePNG && mime != "image/jpeg") || len(edited) > maxResultBytes {
		return images.ImageResult{}, noImage
	}
	return images.ImageResult{ProviderJobID: response.ID, ImageBytes: edited, MIMEType: mime}, nil
}

func downloadGPTi2ResultImage(ctx context.Context, client *http.Client, baseURL string, resultOrigins []string, assetURL string, maxResultBytes int64) ([]byte, error) {
	rejectedDownload := &images.ClassifiedError{Code: images.CodeInvalidImageData, Message: "GPTi2's image could not be downloaded."}
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, rejectedDownload
	}
	asset, err := base.Parse(assetURL)
	if err != nil || asset.User != nil || asset.Opaque != "" || asset.Host == "" || (asset.Scheme != "http" && asset.Scheme != "https") {
		return nil, rejectedDownload
	}
	allowed := asset.Scheme == base.Scheme && strings.EqualFold(asset.Host, base.Host)
	if !allowed && asset.Scheme == "https" {
		origin := asset.Scheme + "://" + asset.Host
		for _, trusted := range resultOrigins {
			if strings.EqualFold(origin, trusted) {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		return nil, rejectedDownload
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.String(), nil)
	if err != nil {
		return nil, rejectedDownload
	}
	// Do not follow redirects even if the caller's client allows them.
	downloadClient := *client
	downloadClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	downloadClient.Jar = nil
	response, err := downloadClient.Do(request)
	interrupted := &images.ClassifiedError{Code: images.CodeProviderOutcomeUnknown, Message: "Could not finish downloading the GPTi2 result."}
	if err != nil {
		return nil, interrupted
	}
	defer response.Body.Close()
	if response.StatusCode >= 500 || response.StatusCode == http.StatusTooManyRequests || response.StatusCode == http.StatusRequestTimeout {
		return nil, interrupted
	}
	if response.StatusCode != http.StatusOK {
		return nil, rejectedDownload
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResultBytes+1))
	if err != nil {
		return nil, interrupted
	}
	return data, nil
}

func terminalEditFailure(detail *gpti2ErrorDetail) *images.ClassifiedError {
	failure := gpti2EditError(http.StatusOK, detail)
	if failure.Code == images.CodeProviderOutcomeUnknown {
		// A terminal job status is definitive even if the provider's
		// own processing failed because of an upstream timeout.
		failure = &images.ClassifiedError{Code: images.CodeProviderError, Message: "GPTi2 marked this edit as failed."}
	}
	return failure
}
