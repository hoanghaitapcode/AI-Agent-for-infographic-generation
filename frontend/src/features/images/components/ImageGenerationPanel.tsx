"use client";

import { limitPrompt, promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";

import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { sessionIdentity } from "@/features/auth/session-identity";
import { isQuoteError } from "@/features/billing/api";
import { ChargeReceipt } from "@/features/billing/ChargeReceipt";
import { QuoteSummary, useQuote } from "@/features/billing/QuoteSummary";
import { Modal } from "@/components/common/Modal";
import Image from "next/image";
import { useLocale, useTranslations } from "next-intl";
import { imageErrorKey } from "../errors";
import { getPromptErrorTitle, getPromptErrorDescription } from "../language";
import { useCapability, type CapabilityFetcher } from "../useCapability";
import { useImagePricing } from "../useImagePricing";
import type { DocumentPersistence } from "../../editor/persistence";
import type { ImageElement } from "../../editor/types";
import { applyImageResult, type ApplyImageResultConflict } from "../../editor/adapters/imageLayerAdapter";
import { imageAPI } from "../api";
import { boundedImageRequest } from "../request-lifetime";
import { useImageWorkflow } from "../useImageWorkflow";
import {
  ASPECT_RATIOS,
  RESOLUTION_TIERS,
  QUALITY_OPTIONS,
  getImageDimensions,
  formatPriceVnd,
  type AspectRatio,
  type ResolutionTier,
  type ImageQuality,
} from "../sizes";

const knownImageErrorCodes = [
  "insufficient_balance", "invalid_api_key", "rate_limit_exceeded", "too_many_jobs",
  "server_draining", "content_policy_violation", "invalid_size", "invalid_quality",
  "image_truncated", "invalid_image", "too_many_images", "images_too_large",
  "prompt_too_long", "invalid_request", "provider_unavailable", "provider_timeout",
] as const;

export type ImageGenerationPanelProps = {
  userId: string;
  artifactId: string | null;
  sessionEpoch: number;
  projectId: string;
  targetElement: ImageElement | null;
  baseRevision: number;
  persistence: DocumentPersistence;
  api?: Pick<typeof imageAPI, "uploadAsset" | "generateImage" | "getJobStatus"> & Partial<Pick<typeof imageAPI, "enhancePrompt" | "getCapabilities">>;
  capabilityFetcher?: CapabilityFetcher;
  onApplied?: (assetId: string) => void;
};

export function ImageGenerationPanel(props: ImageGenerationPanelProps) {
  return <ImageGenerationSession key={JSON.stringify([props.userId, props.projectId, props.artifactId, props.sessionEpoch, props.targetElement?.id ?? null])} {...props} />;
}

function ImageGenerationSession({
  projectId, userId, artifactId, sessionEpoch,
  targetElement,
  baseRevision,
  persistence,
  api = imageAPI,
  capabilityFetcher,
  onApplied,
}: ImageGenerationPanelProps) {
  const t = useTranslations("imagePanel");
  const vi = useLocale() === "vi";
  const tc = useTranslations("capability");
  const mounted = useRef(false);
  const lifetime = useRef(new AbortController());
  const identity = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const available = Boolean(userId && identity.epoch === sessionEpoch);
  const isCurrent = () => mounted.current && sessionIdentity.getSnapshot().epoch === sessionEpoch;
  useEffect(() => {
    const controller = new AbortController();
    lifetime.current = controller;
    mounted.current = true;
    const unsubscribe = sessionIdentity.subscribe(() => { if (sessionIdentity.getSnapshot().epoch !== sessionEpoch) controller.abort("scope_changed"); });
    return () => { mounted.current = false; controller.abort("scope_changed"); unsubscribe(); };
  }, [sessionEpoch]);
  const [prompt, setPrompt] = useState("");
  const [aspectRatio, setAspectRatio] = useState<AspectRatio>("1:1");
  const [resolution, setResolution] = useState<ResolutionTier>("1k");
  const [quality, setQuality] = useState<ImageQuality>("low");
  const currentSize = getImageDimensions(aspectRatio, resolution);
  const attemptDocumentId = useRef<string | null>(null);
  const mutationPending = useRef(false);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [applyConflict, setApplyConflict] = useState<ApplyImageResultConflict | null>(null);
  const [applying, setApplying] = useState(false);
  const [applied, setApplied] = useState(false);
  const [confirmNew, setConfirmNew] = useState(false);

  const [enhancing, setEnhancing] = useState(false);
  const [enhanceError, setEnhanceError] = useState<string | null>(null);
  const [originalPromptBackup, setOriginalPromptBackup] = useState<string | null>(null);

  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [uploadedAsset, setUploadedAsset] = useState<{ assetId: string; url: string; revision: number; documentId: string } | null>(null);
  const [fileName, setFileName] = useState("");
  const [addingFrame, setAddingFrame] = useState(false);

  const capabilityFetch = useCallback<CapabilityFetcher>(
    (signal) => {
      if (typeof api.getCapabilities === "function") return api.getCapabilities!(signal);
      return imageAPI.getCapabilities(signal);
    },
    [api]
  );
  const capability = useCapability(capabilityFetcher ?? capabilityFetch, capabilityFetcher ?? api.getCapabilities ?? imageAPI.getCapabilities);
  const pricing = useImagePricing(available && targetElement && capability.providerMode === "real" ? sessionEpoch : null);
  const estimate = pricing?.generate(currentSize, quality);
  const generationLocked =
    capability.status === "ready" && capability.providerMode === "unavailable";

  const scope = available && targetElement
    ? { projectId, artifactId, targetId: targetElement.id, baseRevision, sessionEpoch }
    : null;

  const { workflow, state: workflowState } = useImageWorkflow({
    api: { generateImage: api.generateImage, getJobStatus: api.getJobStatus },
    commit: {
      apply: async ({ assetId, targetId, signal }) => {
        const snapshot = persistence.snapshot().draft;
        const revision = workflowState.attempt?.baseRevision ?? baseRevision;
        const documentId = attemptDocumentId.current;
        if (documentId && documentId !== snapshot?.documentId) {
          return { success: false, reason: "element_missing" as const, status: 409 };
        }
        const outcome = await applyImageResult(persistence, targetId, revision, assetId, signal);
        return outcome.success
          ? { success: true as const, assetId }
          : { success: false as const, reason: outcome.reason, message: outcome.message };
      },
    },
    scope,
  });

  // Derived from the shared workflow — no mirrored state effect (avoids update loops).
  const attemptView = workflowState.attempt;
  const polling = workflowState.phase === "polling";
  const isContentLocked = targetElement?.locks?.content ?? false;
  const input = { prompt: prompt.trim(), targetId: targetElement?.id, size: currentSize, quality };
  const quote = useQuote(available && capability.providerMode === "real" && !isContentLocked &&
    !attemptView && input.targetId && input.prompt
    ? { operation: "generate", projectId, artifactId: artifactId ?? undefined, input: { ...input, baseRevision } }
    : null, false, capability);
  const quoteBlocked = !attemptView && quote.blocked;
  const pollError = (() => {
    if (workflowState.error?.kind !== "poll") return null;
    if (workflowState.error.code === "poll_timed_out" || workflowState.error.code === "budget") return "budget";
    if (workflowState.error.status === 401) return "session";
    if (workflowState.error.status === 409) return "conflict";
    return "statusFailed";
  })();

  const handleAddImageFrame = async () => {
    const draft = persistence.snapshot().draft;
    if (!available || !isCurrent() || !draft || mutationPending.current) return;
    mutationPending.current = true;
    setAddingFrame(true); setUploadError(null);
    const size = Math.min(320, draft.canvas.width, draft.canvas.height);
    const element: ImageElement = { id: "illustration-" + crypto.randomUUID(), kind: "image", assetId: null, fit: "contain", altText: "",
      frame: { x: Math.max(0, Math.round((draft.canvas.width - size) / 2)), y: Math.max(0, Math.round((draft.canvas.height - size) / 2)), width: size, height: size },
      locks: { position: false, size: false, content: false } };
    try {
      const saved = await boundedImageRequest(15000, signal => persistence.applyUpdate({ ...draft, elements: [...draft.elements, element] }, signal), lifetime.current.signal);
      if (!isCurrent()) return;
      if (!saved) setUploadError(t(imageErrorKey({ status: persistence.snapshot().errorStatus })));
      else onApplied?.("");
    } catch (error) {
      if (isCurrent()) setUploadError(t(imageErrorKey(error)));
    } finally {
      mutationPending.current = false;
      if (isCurrent()) setAddingFrame(false);
    }
  };

  if (!targetElement) {
    return <section aria-label={t("title")} className="space-y-3 rounded-xl border border-border bg-card p-3 text-card-foreground">
      <p role="status" aria-live="polite">{t(addingFrame ? "applying" : "noTarget")}</p>
      <p className="text-xs">{t("chooseTarget")}</p>
      {uploadError && <p role="alert" className="text-xs text-destructive">{uploadError}</p>}
      <button type="button" className="rounded border border-border bg-muted p-2 text-xs disabled:opacity-50"
        disabled={addingFrame || !available} onClick={handleAddImageFrame}>{t("addFrame")}</button>
    </section>;
  }

  const handleGenerate = async () => {
    if (!available || !isCurrent() || quoteBlocked || (!attemptView && (!prompt.trim() || promptLength(prompt) > PROMPT_MAX_LENGTH)) || workflowState.phase === "polling" || workflowState.phase === "submitting" || mutationPending.current || isContentLocked) return;
    mutationPending.current = true;

    setSubmitting(true);
    setSubmitError(null);
    setApplyConflict(null);

    if (!attemptView) attemptDocumentId.current = persistence.snapshot().draft?.documentId ?? null;
    try {
      // The workflow replays the frozen payload and key for uncertain attempts.
      await workflow.start({ ...input, quoteToken: quote.token });
      if (!isCurrent()) return;
      const next = workflow.getState();
      if (!next.attempt && next.error && isQuoteError(next.error.code)) {
        quote.refresh();
        setSubmitError(vi ? "Vui lòng kiểm tra báo giá mới trước khi thử lại." : "Check the latest quote before trying again.");
      } else if (next.error?.kind === "submit" || (next.attempt && !next.attempt.jobId && next.error)) {
        setSubmitError(t(imageErrorKey({ status: next.error.status, code: next.error.code })));
      }
    } finally {
      mutationPending.current = false;
      if (isCurrent()) setSubmitting(false);
    }
  };

  const handleNewJob = () => {
    if (mutationPending.current) return;
    workflow.clearAttempt();
    attemptDocumentId.current = null;
    setSubmitError(null);
    setApplyConflict(null);
    setEnhanceError(null);
    setOriginalPromptBackup(null);
    setConfirmNew(false);
    setApplied(false);
  };

  const handleStopTracking = () => {
    workflow.stopTracking();
  };

  const handleCheckStatus = () => {
    void workflow.check();
  };

  const handleEnhance = async () => {
    if (!available || !isCurrent() || !prompt.trim() || promptLength(prompt) > PROMPT_MAX_LENGTH || mutationPending.current || polling || attemptView || isContentLocked) return;
    mutationPending.current = true;

    setEnhancing(true);
    setEnhanceError(null);
    try {
      if (!api.enhancePrompt) {
        throw new Error("Tính năng tối ưu prompt chưa được hỗ trợ.");
      }
      const res = await boundedImageRequest(15000, signal => api.enhancePrompt!(projectId, prompt.trim(), signal), lifetime.current.signal);
      if (!isCurrent()) return;
      if (typeof res.enhancedPrompt !== "string" || !res.enhancedPrompt.trim() || promptLength(res.enhancedPrompt) > PROMPT_MAX_LENGTH) throw new Error("Invalid prompt response");
      setOriginalPromptBackup(prompt);
      setPrompt(res.enhancedPrompt);
    } catch (err: unknown) {
      if (isCurrent()) setEnhanceError(t(imageErrorKey(err)));
    } finally {
      mutationPending.current = false;
      if (isCurrent()) setEnhancing(false);
    }
  };

  const handleUndoEnhance = () => {
    if (originalPromptBackup) {
      setPrompt(originalPromptBackup);
      setOriginalPromptBackup(null);
      setEnhanceError(null);
    }
  };


  const handleApply = async (assetId: string, revision = attemptView?.baseRevision ?? baseRevision, documentId = attemptDocumentId.current) => {
    if (!available || !isCurrent() || mutationPending.current) return;
    mutationPending.current = true;
    setApplying(true);
    setApplyConflict(null);
    try {
      if (documentId !== persistence.snapshot().draft?.documentId) throw Object.assign(new Error("Document changed"), { status: 409 });
      // Align workflow scope revision with the apply-time document context.
      workflow.setScope({ projectId, artifactId, targetId: targetElement.id, baseRevision: revision, sessionEpoch });
      const outcome = await workflow.apply({ assetId, targetId: targetElement.id });
      if (!isCurrent()) return;
      if (!outcome) return;
      if (outcome.success) {
        setApplied(true);
        if (onApplied) onApplied(assetId);
      } else {
        setApplyConflict({
          success: false,
          reason: outcome.reason,
          message: outcome.message ?? (persistence.snapshot().errorStatus ? t(imageErrorKey({ status: persistence.snapshot().errorStatus })) : t("conflict")),
        });
      }
    } catch (error) {
      if (isCurrent()) setApplyConflict({ success: false, reason: "update_failed", message: t(imageErrorKey(error)) });
    } finally {
      mutationPending.current = false;
      if (isCurrent()) setApplying(false);
    }
  };

  const handleFileUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!available || !isCurrent() || !file || mutationPending.current || polling || workflowState.attempt?.jobId || isContentLocked) return;
    mutationPending.current = true;

    setUploading(true);
    setApplied(false);
    setFileName(file.name);
    const uploadDocument = persistence.snapshot().draft;
    setUploadError(null);
    setUploadedAsset(null);

    try {
      const res = await boundedImageRequest(30000, signal => api.uploadAsset(projectId, file, prompt || undefined, signal), lifetime.current.signal);
      if (!isCurrent()) return;
      if (!/^[0-9a-f-]{36}$/i.test(res.assetId) || res.projectId !== projectId || !uploadDocument) throw new Error("Invalid asset response");
      setUploadedAsset({ assetId: res.assetId, url: `/api/v1/assets/${res.assetId}`, revision: uploadDocument.revision, documentId: uploadDocument.documentId });
    } catch (err: unknown) {
      if (isCurrent()) setUploadError(t(imageErrorKey(err)));
    } finally {
      mutationPending.current = false;
      if (isCurrent()) setUploading(false);
    }
  };

  const job = workflowState.job;
  const activeJobId = workflowState.attempt?.jobId ?? null;
  const busy = submitting || enhancing || uploading || applying || !available;
  const button = "rounded-lg border border-border bg-muted px-3 py-2 text-xs text-foreground hover:bg-accent disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-ring";
  const status = submitting ? "submitting" : applying ? "applying" : enhancing ? "enhancing" : uploading ? "uploading"
    : pollError ? pollError : polling ? "polling" : job?.errorCode === "outcome_unknown" || workflowState.error?.code === "provider_outcome_unknown" ? "outcomeUnknown" : applied || workflowState.phase === "applied" ? "applied" : job?.status ?? "idle";
  return <section aria-label={t("title")} className="min-w-0 space-y-3 rounded-xl border border-border bg-card p-3 text-card-foreground">
    <h3 className="font-semibold">{t("title")}</h3>
    <p className="text-xs text-muted-foreground break-words">
      {capability.status === "loading"
        ? tc("loading")
        : capability.status === "error"
        ? tc("loadFailed")
        : tc("current", { mode: tc(`mode.${capability.providerMode ?? "unknown"}`) })}
    </p>
    {capability.status === "error" && (
      <button type="button" className="rounded border border-border bg-muted p-2 text-xs disabled:opacity-50" onClick={capability.retry}>
        {tc("retry")}
      </button>
    )}
    <p className="text-xs text-muted-foreground break-words">{t(job?.providerMode === "mock" ? "providerMock" : job?.providerMode === "real" ? "providerReal" : "providerUnknown")}</p>
    <p role="status" aria-live="polite" aria-atomic="true" className="break-words text-xs">{t(status)}</p>
    <p className="break-all text-xs">{t("target")}: <code>{targetElement.id}</code></p>
    <p className="text-xs">{t("revision", { revision: attemptView?.baseRevision ?? baseRevision })}</p>
    {isContentLocked && <p className="text-xs text-destructive">{t("locked")}</p>}
    <label className="block space-y-1 text-xs">{t("upload")}
      <input type="file" accept="image/png,image/jpeg" aria-label={t("upload")} disabled={busy || polling || Boolean(activeJobId) || isContentLocked}
        className="block w-full min-w-0 text-xs" onClick={event => { event.currentTarget.value = ""; }} onChange={handleFileUpload} />
    </label>
    {uploadError && <p role="alert" className="text-xs text-destructive">{uploadError}</p>}
    {fileName && <p className="break-all text-xs">{t("selectedFile", { name: fileName })}</p>}
    {uploadedAsset && <div className="space-y-2">
      <p className="text-xs">{t("uploaded")}</p>
      <Image src={uploadedAsset.url} alt={t("uploadedAlt")} width={64} height={64} unoptimized />
      <button type="button" className={button} disabled={busy || applied || isContentLocked} onClick={() => void handleApply(uploadedAsset.assetId, uploadedAsset.revision, uploadedAsset.documentId)}>{t("applyUpload")}</button>
    </div>}
    <label className="block space-y-1 text-xs">{t("prompt")}
      <textarea value={prompt} rows={3} placeholder={t("placeholder")} disabled={busy || polling || isContentLocked}
        className="block w-full min-w-0 rounded-lg border border-input bg-background p-2 text-foreground" onChange={event => setPrompt(limitPrompt(event.target.value))} />
    </label>
    <div className="flex flex-wrap gap-2">
      <button type="button" className={button} onClick={handleEnhance} disabled={!prompt.trim() || busy || polling || Boolean(attemptView) || isContentLocked}>{t("enhance")}</button>
      {originalPromptBackup && <button type="button" className={button} disabled={busy || polling || Boolean(attemptView)} onClick={handleUndoEnhance}>{t("undo")}</button>}
    </div>
    {originalPromptBackup && <p className="text-xs text-muted-foreground">{t("enhanced")}</p>}
    {enhanceError && <p role="alert" className="text-xs text-destructive">{enhanceError}</p>}

    <div className="space-y-2 rounded-lg border border-border/70 p-2 text-xs bg-muted/20">
      <div className="flex items-center justify-between">
        <label htmlFor="panel-aspect-ratio" className="font-semibold">{t("aspectRatio")}</label>
        <span className="font-mono text-[11px] text-primary">{aspectRatio}</span>
      </div>
      <select
        id="panel-aspect-ratio"
        value={aspectRatio}
        disabled={busy || polling || Boolean(attemptView) || isContentLocked}
        className="block w-full min-w-0 rounded border border-input bg-background p-1.5 text-xs text-foreground"
        onChange={e => setAspectRatio(e.target.value as AspectRatio)}
      >
        {ASPECT_RATIOS.map(r => (
          <option key={r.id} value={r.id}>
            {r.label}: {r.descriptionVi}
          </option>
        ))}
      </select>

      <div className="flex items-center justify-between pt-1">
        <span className="font-semibold">{t("resolution")}</span>
        <span className="font-mono text-[11px] text-primary">{currentSize}</span>
      </div>
      <div className="grid grid-cols-3 gap-1">
        {RESOLUTION_TIERS.map(res => {
          const dim = getImageDimensions(aspectRatio, res.id);
          const isSelected = resolution === res.id;
          return (
            <button
              key={res.id}
              type="button"
              disabled={busy || polling || Boolean(attemptView) || isContentLocked}
              onClick={() => setResolution(res.id)}
              className={`rounded border p-1 text-[11px] transition-colors ${
                isSelected
                  ? "border-primary bg-primary/10 text-primary font-semibold"
                  : "border-border bg-background text-muted-foreground hover:bg-muted"
              }`}
              title={`${res.nameVi}: ${dim}`}
            >
              <span className="block font-medium">{res.label}</span>
              <span className="block text-[9px] opacity-75">{dim}</span>
            </button>
          );
        })}
      </div>

      <div className="flex items-center justify-between pt-1">
        <span className="font-semibold">{t("quality")}</span>
        <span className="font-mono text-[11px] text-primary">{quality.toUpperCase()}</span>
      </div>
      <div className="grid grid-cols-3 gap-1">
        {QUALITY_OPTIONS.map(q => {
          const isSelected = quality === q.id;
          const price = pricing?.generate(currentSize, q.id);
          return (
            <button
              key={q.id}
              type="button"
              disabled={busy || polling || Boolean(attemptView) || isContentLocked}
              onClick={() => setQuality(q.id)}
              className={`rounded border p-1 text-[11px] transition-colors ${
                isSelected
                  ? "border-primary bg-primary/10 text-primary font-semibold"
                  : "border-border bg-background text-muted-foreground hover:bg-muted"
              }`}
              title={vi ? q.detailVi : q.detailEn}
            >
              <span className="block font-medium">{vi ? q.labelVi : q.labelEn}</span>
              {price !== undefined && <span className="block text-[9px] opacity-80 font-mono">({formatPriceVnd(price)})</span>}
            </button>
          );
        })}
      </div>

      {!capability.billing && estimate !== undefined && <div className="flex flex-wrap items-center justify-between gap-1 rounded bg-muted/50 px-2 py-1.5 text-xs">
        <span className="text-muted-foreground">{t("estimatedPrice")}</span>
        <span className="font-bold text-primary font-mono">{formatPriceVnd(estimate)}</span>
        <span className="text-muted-foreground">{t("priceNote")}</span>
      </div>}
    </div>

    {!attemptView && <QuoteSummary quote={quote} />}
    {job?.creditCharge && <ChargeReceipt jobId={job?.jobId} charge={job.creditCharge} />}
    {attemptView && <p className="text-xs text-muted-foreground">{t("frozen")}</p>}
    {generationLocked && <p role="status" className="text-xs text-muted-foreground break-words">{tc("unavailableLock")}</p>}
    <div className="flex flex-wrap gap-2">
      <button type="button" className={button} disabled={!prompt.trim() || busy || polling || Boolean(activeJobId) || isContentLocked || generationLocked || quoteBlocked} onClick={handleGenerate}>
        {t(submitting ? "submitting" : "generate")}{!attemptView && quote.credits && ` · ${quote.credits}`}
      </button>
      {submitError && attemptView && !activeJobId && <button type="button" className={button} disabled={busy || isContentLocked} onClick={handleGenerate}>{t("retry")}</button>}
      {attemptView && <button type="button" className={button} disabled={busy} onClick={() => setConfirmNew(true)}>{t("newAttempt")}</button>}
      {polling && <button type="button" className={button} onClick={handleStopTracking}>{t("stop")}</button>}
      {(pollError || job?.errorCode === "outcome_unknown") && activeJobId && !polling && <button type="button" className={button} disabled={busy} onClick={handleCheckStatus}>{t("check")}</button>}
    </div>
    {submitError && <p role="alert" className="text-xs text-destructive">{submitError}</p>}
    {(job?.status === "failed" || job?.status === "cancelled") && job.errorCode !== "outcome_unknown" && job.errorCode !== "provider_outcome_unknown" && (
      <div role="alert" className="rounded-lg border border-destructive/40 bg-destructive/10 p-2.5 text-xs text-destructive space-y-1">
        <p className="font-semibold">{job.errorCode && knownImageErrorCodes.includes(job.errorCode as (typeof knownImageErrorCodes)[number]) ? getPromptErrorTitle(job.errorCode, prompt, t(`errorCodes.${job.errorCode}`)) : t("failed")}</p>
        {job.errorCode && knownImageErrorCodes.includes(job.errorCode as (typeof knownImageErrorCodes)[number]) && (
          <p className="text-muted-foreground break-words">{getPromptErrorDescription(job.errorCode, prompt, job.error)}</p>
        )}
      </div>
    )}
    <Modal open={confirmNew} onOpenChange={setConfirmNew} title={t("newAttempt")} description={t("newWarning")}>
      <div className="mt-4 flex flex-wrap gap-2">
      <button type="button" className={button} onClick={handleNewJob}>{t("confirmNew")}</button>
      <button type="button" className={button} onClick={() => setConfirmNew(false)}>{t("keepAttempt")}</button>
      </div>
    </Modal>
    {job?.status === "succeeded" && job.resultAssetId && <div className="space-y-2">
      <Image src={`/api/v1/assets/${job.resultAssetId}`} alt={t("generatedAlt")} width={80} height={80} unoptimized />
      <button type="button" className={button} disabled={busy || applied || isContentLocked} onClick={() => void handleApply(job.resultAssetId!)}>{t("apply", { target: targetElement.id })}</button>
    </div>}
    {applyConflict && <p role="alert" className="text-xs text-destructive">{applyConflict.message}</p>}
  </section>;
}
