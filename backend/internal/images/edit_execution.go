package images

import (
	"context"
	"image"
)

const codeSourceImageUnavailable = "source_image_unavailable"

// executeEdit loads the reserved source only after the worker has claimed the job.
// The request carries any checkpoint, so resuming never needs a new provider key.
func (w *JobWorker) executeEdit(ctx context.Context, job *Job, req GenerateRequest) (ImageResult, error) {
	private := job.isBYOK()
	editor, ok := w.executor.(EditExecutor)
	if job.ProviderMode == "local" {
		return ImageResult{}, safeBYOKFailure("invalid_request")
	}
	if w.service == nil || (!private && !ok) {
		return ImageResult{}, &ClassifiedError{Code: CodeProviderUnavailable, Message: "Image editing is currently unavailable."}
	}
	asset, data, err := w.loadEditAsset(ctx, job.SourceAssetID)
	if err != nil || asset.ProjectID != job.ProjectID {
		return ImageResult{}, &ClassifiedError{Code: codeSourceImageUnavailable, Message: "The source image could not be loaded."}
	}
	if len(data) > maxEditSourceBytes {
		return ImageResult{}, &ClassifiedError{Code: CodeInvalidSourceImage, Message: "The source image exceeds 8 MiB."}
	}
	validated, err := w.validator.ValidateImage(ctx, data)
	if err != nil {
		return ImageResult{}, &ClassifiedError{Code: CodeInvalidSourceImage, Message: "The source image is invalid."}
	}
	send := func(request GenerateRequest, data []byte, mime string) (ImageResult, error) {
		if private {
			return w.service.executeBYOK(ctx, job, request, data, mime)
		}
		return editor.Edit(ctx, request, job.ProviderRequestKey, data, mime)
	}
	if job.Region == nil {
		req.Prompt = job.planEdit(image.Rectangle{}, req).prompt
		return send(req, validated.Bytes, validated.MIME)
	}
	return w.editRegion(ctx, job, req, validated, send)
}
