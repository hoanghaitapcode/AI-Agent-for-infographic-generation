"use client";

import { useEffect, useRef, useState } from "react";
import Image from "next/image";
import type { DocumentPersistence } from "../../editor/persistence";
import type { ImageElement } from "../../editor/types";
import { applyImageResult, type ApplyImageResultConflict } from "../../editor/adapters/imageLayerAdapter";
import { imageAPI, ImageAPIError } from "../api";
import { useImageJobPolling } from "../hooks/useImageJobPolling";

export type ImageGenerationPanelProps = {
  projectId: string;
  targetElement: ImageElement | null;
  baseRevision: number;
  persistence: DocumentPersistence;
  api?: Pick<typeof imageAPI, "uploadAsset" | "generateImage" | "getJobStatus"> & Partial<Pick<typeof imageAPI, "enhancePrompt">>;
  onApplied?: (assetId: string) => void;
};

export function ImageGenerationPanel(props: ImageGenerationPanelProps) {
  return <ImageGenerationSession key={`${props.projectId}:${props.targetElement?.id ?? "new"}`} {...props} />;
}

function ImageGenerationSession({
  projectId,
  targetElement,
  baseRevision,
  persistence,
  api = imageAPI,
  onApplied,
}: ImageGenerationPanelProps) {
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  const [prompt, setPrompt] = useState("");
  const [activeJobId, setActiveJobId] = useState<string | null>(null);
  const [idempotencyKey, setIdempotencyKey] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [applyConflict, setApplyConflict] = useState<ApplyImageResultConflict | null>(null);

  // Prompt enhancement states (Gemini)
  const [enhancing, setEnhancing] = useState(false);
  const [enhanceError, setEnhanceError] = useState<string | null>(null);
  const [originalPromptBackup, setOriginalPromptBackup] = useState<string | null>(null);

  // Upload states
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [uploadedAsset, setUploadedAsset] = useState<{ assetId: string; url: string } | null>(null);
  const [addingFrame, setAddingFrame] = useState(false);

  const { job, polling, error: pollError } = useImageJobPolling({
    jobId: activeJobId,
    enabled: Boolean(activeJobId),
    api,
  });

  const handleAddImageFrame = async () => {
    const draft = persistence.snapshot().draft;
    if (!draft) return;

    setAddingFrame(true);
    try {
      const newElement: ImageElement = {
        id: `illustration-${Date.now().toString(36)}`,
        kind: "image",
        assetId: null,
        fit: "contain",
        altText: "Khung ảnh minh họa",
        frame: {
          x: Math.max(40, Math.round((draft.canvas.width - 320) / 2)),
          y: Math.max(40, Math.round((draft.canvas.height - 320) / 2)),
          width: 320,
          height: 320,
          rotation: 0,
          opacity: 1,
        },
        locks: {
          position: false,
          size: false,
          content: false,
        },
      };

      const updated = persistence.updateDraft({
        ...draft,
        elements: [...draft.elements, newElement],
      });

      if (updated) {
        const saved = await persistence.save();
        if (!mounted.current) return;
        if (!saved) { setUploadError(persistence.snapshot().error ?? "Không thể lưu khung ảnh."); return; }
        if (onApplied) {
          onApplied("");
        }
      }
    } catch (error) {
      if (mounted.current) setUploadError(error instanceof Error ? error.message : "Không thể thêm khung ảnh.");
    } finally {
      if (mounted.current) setAddingFrame(false);
    }
  };

  if (!targetElement) {
    return (
      <div className="p-4 border rounded-xl bg-card shadow-sm space-y-3">
        {uploadError && <p role="alert" className="text-sm text-destructive">{uploadError}</p>}
        <div className="p-4 text-center border-2 border-dashed border-purple-200 dark:border-purple-800 rounded-lg bg-purple-50/50 dark:bg-purple-950/20 space-y-3">
          <div className="text-3xl">🖼️</div>
          <div className="space-y-1">
            <p className="text-sm font-semibold text-foreground">Chưa có khung ảnh trên Canvas</p>
            <p className="text-xs text-muted-foreground">
              Chọn một phần tử hình ảnh (image layer) hoặc bấm nút bên dưới để thêm khung ảnh vào infographic.
            </p>
          </div>
          <button
            type="button"
            onClick={handleAddImageFrame}
            disabled={addingFrame}
            className="inline-flex items-center gap-1.5 px-4 py-2 text-xs font-semibold text-white bg-purple-600 hover:bg-purple-700 rounded-lg shadow-sm disabled:opacity-50 transition-colors cursor-pointer"
          >
            {addingFrame ? (
              <>
                <div className="w-3 h-3 border-2 border-white border-t-transparent rounded-full animate-spin" />
                <span>Đang thêm khung ảnh...</span>
              </>
            ) : (
              <>
                <span>➕</span>
                <span>Thêm khung ảnh vào Canvas</span>
              </>
            )}
          </button>
        </div>
      </div>
    );
  }

  const isContentLocked = targetElement.locks?.content ?? false;

  const handleGenerate = async () => {
    if (!prompt.trim() || submitting || isContentLocked) return;

    setSubmitting(true);
    setSubmitError(null);
    setApplyConflict(null);

    // Generate or reuse idempotency key for retries
    const key = idempotencyKey ?? `idemp-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`;
    setIdempotencyKey(key);

    try {
      const res = await api.generateImage(projectId, {
        targetId: targetElement.id,
        baseRevision,
        prompt: prompt.trim(),
        idempotencyKey: key,
      }, undefined);

      if (!mounted.current) return;
      setActiveJobId(res.jobId);
    } catch (err: unknown) {
      if (!mounted.current) return;
      if (err instanceof ImageAPIError && err.code === "idempotency_conflict") {
        setSubmitError("Lỗi idempotency: Key này đã được gửi trước đó với payload khác (targetId/revision/prompt).");
      } else if (err instanceof Error) {
        setSubmitError(err.message);
      } else {
        setSubmitError("Không thể tạo yêu cầu sinh ảnh.");
      }
    } finally {
      if (mounted.current) setSubmitting(false);
    }
  };

  const handleRetry = () => {
    // Retrying uses the same idempotency key to prevent duplicate job creation
    void handleGenerate();
  };

  const handleNewJob = () => {
    setActiveJobId(null);
    setIdempotencyKey(null);
    setSubmitError(null);
    setApplyConflict(null);
    setEnhanceError(null);
    setOriginalPromptBackup(null);
  };

  const handleEnhance = async () => {
    if (!prompt.trim() || enhancing || submitting || polling || isContentLocked) return;

    setEnhancing(true);
    setEnhanceError(null);
    try {
      if (!api.enhancePrompt) {
        throw new Error("Tính năng tối ưu prompt chưa được hỗ trợ.");
      }
      const res = await api.enhancePrompt(projectId, prompt.trim());
      if (!mounted.current) return;
      setOriginalPromptBackup(prompt.trim());
      setPrompt(res.enhancedPrompt);
    } catch (err: unknown) {
      if (!mounted.current) return;
      if (err instanceof Error) {
        setEnhanceError(err.message);
      } else {
        setEnhanceError("Không thể tối ưu prompt bằng AI.");
      }
    } finally {
      if (mounted.current) setEnhancing(false);
    }
  };

  const handleUndoEnhance = () => {
    if (originalPromptBackup) {
      setPrompt(originalPromptBackup);
      setOriginalPromptBackup(null);
      setEnhanceError(null);
    }
  };


  const handleApply = async (assetId: string) => {
    setApplyConflict(null);
    try {
      const outcome = await applyImageResult(persistence, targetElement.id, baseRevision, assetId);
      if (!mounted.current) return;
      if (outcome.success) {
        if (onApplied) onApplied(assetId);
      } else {
        setApplyConflict(outcome);
      }
    } catch (error) {
      if (mounted.current) setApplyConflict({ success: false, reason: "update_failed", message: error instanceof Error ? error.message : "Không thể áp dụng ảnh." });
    }
  };

  const handleFileUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    setUploading(true);
    setUploadError(null);
    setUploadedAsset(null);

    try {
      const res = await api.uploadAsset(projectId, file, prompt || undefined, undefined);
      if (!mounted.current) return;
      setUploadedAsset({ assetId: res.assetId, url: res.url });
    } catch (err: unknown) {
      if (!mounted.current) return;
      const msg = err instanceof Error ? err.message : "Upload thất bại.";
      setUploadError(msg);
    } finally {
      if (mounted.current) setUploading(false);
    }
  };

  return (
    <div className="p-4 border rounded-xl bg-white shadow-sm space-y-4 max-w-md">
      {/* Provider & Element Header Badge */}
      <div className="flex items-center justify-between pb-2 border-b">
        <h3 className="font-semibold text-gray-800 text-base">Image Studio</h3>
        <span className="px-2 py-0.5 text-xs font-medium bg-purple-100 text-purple-800 rounded-full border border-purple-200">
          Provider: Mock Generator
        </span>
      </div>

      {/* Target Element Info */}
      <div className="text-xs text-gray-600 bg-gray-50 p-2.5 rounded-md space-y-1">
        <div className="flex justify-between">
          <span className="font-medium">Target Element:</span>
          <code className="bg-gray-200 px-1 rounded">{targetElement.id}</code>
        </div>
        <div className="flex justify-between">
          <span className="font-medium">Base Revision:</span>
          <span>r{baseRevision}</span>
        </div>
        {isContentLocked && (
          <div className="text-amber-700 font-semibold mt-1">
            🔒 Nội dung phần tử đang bị khóa (Content Locked).
          </div>
        )}
      </div>

      {/* Upload Section */}
      <div className="space-y-2 pt-1 border-t">
        <label className="block text-xs font-semibold text-gray-700">Tải ảnh lên trực tiếp (Upload Asset)</label>
        <input
          type="file"
          accept="image/png,image/jpeg"
          onChange={handleFileUpload}
          disabled={uploading || isContentLocked}
          className="block w-full text-xs text-gray-500 file:mr-2 file:py-1 file:px-3 file:rounded-md file:border-0 file:text-xs file:font-semibold file:bg-emerald-50 file:text-emerald-700 hover:file:bg-emerald-100"
        />
        {uploading && <p className="text-xs text-emerald-600">Đang tải ảnh lên...</p>}
        {uploadError && <p className="text-xs text-red-600">{uploadError}</p>}
        {uploadedAsset && (
          <div className="p-2 border border-emerald-200 bg-emerald-50 rounded-md space-y-2">
            <p className="text-xs text-emerald-800 font-medium">Tải ảnh thành công!</p>
            <div className="flex items-center justify-between gap-2">
              <Image src={uploadedAsset.url} alt="Uploaded" width={48} height={48} unoptimized className="w-12 h-12 object-cover rounded border" />
              <button
                type="button"
                onClick={() => void handleApply(uploadedAsset.assetId)}
                disabled={isContentLocked}
                className="px-3 py-1.5 text-xs font-medium text-white bg-emerald-600 hover:bg-emerald-700 rounded-md disabled:opacity-50"
              >
                Gắn ảnh đã upload
              </button>
            </div>
          </div>
        )}
      </div>

      {/* AI Generate Form Section */}
      <div className="space-y-2 pt-2 border-t">
        <div className="flex items-center justify-between">
          <label htmlFor="prompt-input" className="block text-xs font-semibold text-gray-700">
            Mô tả hình ảnh (Prompt)
          </label>
          {originalPromptBackup && (
            <span className="text-[11px] font-medium text-emerald-600 bg-emerald-50 px-2 py-0.5 rounded border border-emerald-200">
              ✓ Đã tối ưu bằng AI
            </span>
          )}
        </div>
        <textarea
          id="prompt-input"
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          placeholder="Mô tả hình ảnh muốn sinh (vd: Icon kính hiển vi và bóng đèn, màu sắc tối giản...)"
          disabled={enhancing || submitting || polling || isContentLocked}
          className="w-full text-xs p-2.5 border rounded-lg focus:ring-2 focus:ring-purple-500 focus:outline-none disabled:bg-gray-100"
          rows={3}
        />

        {/* Nút tối ưu prompt với AI & nút hoàn tác */}
        <div className="flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={handleEnhance}
            disabled={!prompt.trim() || enhancing || submitting || polling || isContentLocked}
            className="flex items-center gap-1.5 px-3 py-1.5 text-xs font-medium text-purple-900 bg-purple-50 hover:bg-purple-100 border border-purple-200 rounded-lg shadow-2xs disabled:opacity-50 transition-colors"
          >
            {enhancing ? (
              <>
                <div className="w-3 h-3 border-2 border-purple-600 border-t-transparent rounded-full animate-spin" />
                <span>Đang tối ưu với Gemini...</span>
              </>
            ) : (
              <>
                <span>✨</span>
                <span>Tối ưu với AI</span>
              </>
            )}
          </button>

          {originalPromptBackup && (
            <button
              type="button"
              onClick={handleUndoEnhance}
              disabled={enhancing || submitting || polling}
              className="text-xs text-gray-500 hover:text-gray-800 underline transition-colors"
              title="Khôi phục lại prompt ban đầu trước khi tối ưu"
            >
              ↩️ Hoàn tác prompt gốc
            </button>
          )}
        </div>

        {enhanceError && (
          <div className="p-2 border border-red-200 bg-red-50 text-red-700 text-xs rounded-lg space-y-1">
            <p className="font-semibold">Lỗi tối ưu prompt:</p>
            <p>{enhanceError}</p>
          </div>
        )}

        <div className="flex gap-2 pt-1">
          <button
            type="button"
            onClick={handleGenerate}
            disabled={!prompt.trim() || enhancing || submitting || polling || isContentLocked}
            className="flex-1 px-4 py-2 text-xs font-semibold text-white bg-purple-600 hover:bg-purple-700 rounded-lg shadow-sm disabled:opacity-50 transition-colors"
          >
            {submitting ? "Đang gửi yêu cầu..." : polling ? "Đang xử lý (Polling)..." : "Sinh ảnh mới"}
          </button>
          {activeJobId && (
            <button
              type="button"
              onClick={handleNewJob}
              className="px-3 py-2 text-xs font-medium text-gray-700 bg-gray-100 hover:bg-gray-200 rounded-lg"
            >
              Yêu cầu mới
            </button>
          )}
        </div>
      </div>

      {/* Submit Error */}
      {submitError && (
        <div className="p-3 border border-red-200 bg-red-50 text-red-700 text-xs rounded-lg space-y-1">
          <p className="font-semibold">Lỗi tạo Job:</p>
          <p>{submitError}</p>
          <button
            type="button"
            onClick={handleRetry}
            className="mt-1 px-2.5 py-1 text-xs bg-red-600 text-white rounded hover:bg-red-700"
          >
            Thử lại (Retry với cùng Key)
          </button>
        </div>
      )}

      {/* Polling Error */}
      {pollError && (
        <div className="p-3 border border-amber-200 bg-amber-50 text-amber-800 text-xs rounded-lg">
          <p className="font-semibold">Lỗi kiểm tra trạng thái Job:</p>
          <p>{pollError}</p>
        </div>
      )}

      {/* Job Status & Progress */}
      {job && (
        <div className="p-3 border rounded-lg bg-gray-50 space-y-3">
          <div className="flex items-center justify-between text-xs">
            <span className="font-medium text-gray-700">Trạng thái Job:</span>
            <span
              className={`px-2 py-0.5 rounded-full text-xs font-bold ${
                job.status === "succeeded"
                  ? "bg-green-100 text-green-800"
                  : job.status === "failed" || job.status === "cancelled"
                  ? "bg-red-100 text-red-800"
                  : "bg-blue-100 text-blue-800"
              }`}
            >
              {job.status.toUpperCase()}
            </span>
          </div>

          {(job.status === "queued" || job.status === "running") && (
            <div className="flex items-center gap-2 text-xs text-blue-700 animate-pulse">
              <div className="w-3 h-3 border-2 border-blue-600 border-t-transparent rounded-full animate-spin" />
              <span>Đang sinh ảnh từ mock provider...</span>
            </div>
          )}

          {job.status === "succeeded" && job.assetUrl && (
            <div className="space-y-2.5 pt-1 border-t">
              <p className="text-xs font-semibold text-green-800">Ảnh sinh hoàn tất!</p>
              <div className="flex items-center gap-3">
                <Image
                  src={job.assetUrl}
                  alt="Generated Result"
                  width={80}
                  height={80}
                  unoptimized
                  className="w-20 h-20 object-cover rounded-lg border shadow-sm"
                />
                <div className="flex-1 space-y-1">
                  <button
                    type="button"
                    onClick={() => job.resultAssetId && void handleApply(job.resultAssetId)}
                    disabled={isContentLocked}
                    className="w-full px-3 py-2 text-xs font-semibold text-white bg-green-600 hover:bg-green-700 rounded-lg shadow-sm disabled:opacity-50"
                  >
                    Gắn vào phần tử ({targetElement.id})
                  </button>
                </div>
              </div>
            </div>
          )}

          {job.status === "failed" && (
            <div className="text-xs text-red-600 space-y-1">
              <p className="font-semibold">Sinh ảnh thất bại:</p>
              <p>{job.error || "Có lỗi xảy ra tại adapter."}</p>
              <button
                type="button"
                onClick={handleRetry}
                className="mt-1 px-3 py-1 bg-red-600 text-white rounded text-xs hover:bg-red-700"
              >
                Thử lại (Retry)
              </button>
            </div>
          )}
        </div>
      )}

      {/* Apply Conflict Warning */}
      {applyConflict && (
        <div className="p-3 border border-amber-300 bg-amber-50 text-amber-900 text-xs rounded-lg space-y-1">
          <p className="font-bold flex items-center gap-1">
            ⚠️ Xung đột khi gắn ảnh (Chưa tự động áp dụng):
          </p>
          <p>{applyConflict.message}</p>
          <p className="text-[11px] text-amber-700 italic">
            Kết quả sinh ảnh được giữ lại trong danh sách chờ. Bạn có thể kiểm tra lại tài liệu trước khi thử áp dụng lại.
          </p>
        </div>
      )}
    </div>
  );
}
