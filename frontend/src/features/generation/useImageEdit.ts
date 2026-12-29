"use client";

import { useEffect, useRef, useState } from "react";
import { sessionIdentity } from "@/features/auth/session-identity";
import { editImage, getImageEditStatus, getLatestImageEdit, imageAPI, type EditImageRequest, type ImageEditJob, type ImageEditSource, type LayoutSelection } from "@/features/images/api";
import { boundedImageRequest } from "@/features/images/request-lifetime";
import { defaultDeadlines } from "@/features/images/workflow";
import type { ImageBilling } from "@/features/image-billing/model";
import { immutableImageBilling, parseImageBilling } from "@/features/image-billing/payload";
import { APIError } from "@/lib/api/client";
import { isQuoteError } from "@/features/billing/api";
import { refreshWallet } from "@/features/billing/wallet";
import { selectionOf } from "./layoutPrompt";
import { promptLength, PROMPT_MAX_LENGTH, REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";

export type EditDraftSource = ImageEditSource | { file: File };

type Attempt = { request: EditImageRequest; jobId?: string };
type SubmitOutcome = "accepted" | "recoverable" | "keep-draft";
type EditError = "lookupFailed" | "uploadFailed" | "unconfirmed" | "quoteRejected" | "submitFailed" | "credentialUnavailable" | "providerUnavailable" | "statusFailed";
type EditState = {
  busy: "checking" | "uploading" | "submitting" | null;
  job: ImageEditJob | null;
  attempt: Attempt | null;
  error: EditError | null;
};

const initialState: EditState = { busy: "checking", job: null, attempt: null, error: null };

function readAttempt(key: string): Attempt | null {
  try {
    const saved = JSON.parse(sessionStorage.getItem(key) ?? "null");
    const req = saved?.request;
    if (!req || typeof req.prompt !== "string" || !req.prompt.trim() || promptLength(req.prompt) > PROMPT_MAX_LENGTH ||
      typeof req.idempotencyKey !== "string" || !req.idempotencyKey ||
      (saved.jobId !== undefined && (typeof saved.jobId !== "string" || !saved.jobId))) return null;
    const sourceAssetId = typeof req.sourceAssetId === "string" ? req.sourceAssetId : "";
    const sourceVersionId = typeof req.sourceVersionId === "string" ? req.sourceVersionId : "";
    if (Boolean(sourceAssetId) === Boolean(sourceVersionId)) return null;
    const source = sourceVersionId ? { sourceVersionId } : { sourceAssetId };
    const imageBilling = req.imageBilling === undefined ? undefined : parseImageBilling(req.imageBilling);
    if (imageBilling === null) return null;
    return {
      request: { ...source, ...selectionOf(req), prompt: req.prompt, idempotencyKey: req.idempotencyKey, ...(imageBilling ? { imageBilling } : {}) },
      jobId: saved.jobId,
    };
  } catch { return null; }
}

function saveAttempt(key: string, attempt: Attempt | null) {
  try {
    if (attempt) sessionStorage.setItem(key, JSON.stringify({ ...attempt, request: { ...attempt.request, quoteToken: undefined } }));
    else sessionStorage.removeItem(key);
    return true;
  } catch {
    // The latest-job endpoint can still recover an accepted edit.
    return false;
  }
}

function isPending(job: ImageEditJob) {
  return job.status === "queued" || job.status === "running";
}

function checkJob(job: ImageEditJob, projectId: string, artifactId: string, expected?: { jobId?: string; idempotencyKey?: string }) {
  if (!job || job.kind !== "edit_image" || !job.jobId || job.projectId !== projectId || job.artifactId !== artifactId ||
    !["queued", "running", "succeeded", "failed", "cancelled"].includes(job.status) ||
    (expected?.jobId && job.jobId !== expected.jobId) ||
    (expected?.idempotencyKey && job.idempotencyKey !== expected.idempotencyKey)) {
    throw new Error("Unexpected image edit job response");
  }
}

export function useImageEdit(projectId: string, artifactId: string | undefined, sessionScope: number | null) {
  const scope = JSON.stringify([projectId, artifactId, sessionScope]);
  const [stateScope, setStateScope] = useState(scope);
  const [state, setState] = useState(initialState);
  const [lookup, setLookup] = useState(0);
  const [poll, setPoll] = useState(0);
  const context = useRef<{ key: string; controller: AbortController } | null>(null);
  const sending = useRef<AbortController | null>(null);

  if (stateScope !== scope) {
    setStateScope(scope);
    setState(initialState);
  }

  useEffect(() => {
    if (!artifactId || sessionScope === null) return;
    const { userId } = sessionIdentity.getSnapshot();
    if (!userId) return;
    const controller = new AbortController();
    const key = `infocraft:image-edit:${JSON.stringify([userId, projectId, artifactId])}`;
    context.current = { key, controller };
    const active = () => !controller.signal.aborted && sessionIdentity.getSnapshot().epoch === sessionScope;

    void Promise.resolve().then(async () => {
      if (!active()) return;
      const attempt = readAttempt(key);
      if (attempt?.jobId) {
        setState({ ...initialState, busy: null, attempt });
        return;
      }
      try {
        const { job: latest } = await boundedImageRequest(defaultDeadlines.pollMs, signal => getLatestImageEdit(projectId, artifactId, signal), controller.signal);
        if (!active()) return;
        const job = attempt && latest?.idempotencyKey !== attempt.request.idempotencyKey ? null : latest;
        if (job) checkJob(job, projectId, artifactId);
        const nextAttempt = attempt && job ? { ...attempt, jobId: job.jobId } : attempt;
        if (job && nextAttempt) saveAttempt(key, isPending(job) ? nextAttempt : null);
        setState({ busy: null, job, attempt: nextAttempt, error: nextAttempt && !job ? "unconfirmed" : null });
      } catch {
        if (active()) setState({ busy: null, job: null, attempt, error: attempt ? "unconfirmed" : "lookupFailed" });
      }
    });

    return () => {
      controller.abort("scope_changed");
      if (context.current?.controller === controller) context.current = null;
      if (sending.current === controller) sending.current = null;
    };
  }, [artifactId, lookup, projectId, sessionScope]);

  const pollJobId = state.job && isPending(state.job) ? state.job.jobId : !state.job ? state.attempt?.jobId : undefined;
  const pending = Boolean(pollJobId);
  const pollRequestKey = state.attempt?.request.idempotencyKey;
  const unknownJob = state.job?.errorCode === "provider_outcome_unknown" ? state.job : null;

  useEffect(() => {
    if (!artifactId || sessionScope === null || !pollJobId) return;
    const current = context.current;
    if (!current) return;
    const activeJobId = pollJobId;
    const activeArtifactId = artifactId;
    const controller = new AbortController();
    const deadline = Date.now() + defaultDeadlines.budgetMs;
    let timer: ReturnType<typeof setTimeout>;
    const active = () => !current.controller.signal.aborted && !controller.signal.aborted && sessionIdentity.getSnapshot().epoch === sessionScope;

    async function refresh() {
      try {
        const remaining = deadline - Date.now();
        if (remaining <= 0) throw new Error("Image edit status check timed out");
        const job = await boundedImageRequest(Math.min(defaultDeadlines.pollMs, remaining), signal => getImageEditStatus(activeJobId, signal), controller.signal);
        if (!active()) return;
        checkJob(job, projectId, activeArtifactId, { jobId: activeJobId, idempotencyKey: pollRequestKey });
        if (!isPending(job)) saveAttempt(current!.key, null);
        setState(previous => ({ ...previous, job: { ...selectionOf(previous.job ?? {}), ...job, prompt: job.prompt ?? previous.job?.prompt }, error: null }));
        if (isPending(job)) timer = setTimeout(() => void refresh(), defaultDeadlines.intervalMs);
      } catch {
        if (active()) setState(previous => ({ ...previous, error: "statusFailed" }));
      }
    }

    void refresh();
    return () => { clearTimeout(timer); controller.abort("scope_changed"); };
  }, [artifactId, poll, pollJobId, pollRequestKey, projectId, sessionScope]);

  async function submit(source: EditDraftSource | undefined, prompt: string, billing: ImageBilling | null,
    confirmedNewEditForJob?: string, selection: LayoutSelection = {}, payment?: { token?: string; onUpload: (source: ImageEditSource) => void }): Promise<SubmitOutcome> {
    const current = context.current;
    if (!artifactId || sessionScope === null || !current || sending.current || pending || state.busy) return "keep-draft";
    const { controller, key } = current;
    const active = () => !controller.signal.aborted && sessionIdentity.getSnapshot().epoch === sessionScope;
    if (!active()) return "keep-draft";
    let attempt = state.error === "unconfirmed" ? state.attempt : null;
    // A lost POST response can replay its original key. A terminal job with
    // an unknown paid outcome is different: a new key may incur a new charge.
    if (!attempt && unknownJob && confirmedNewEditForJob !== unknownJob.jobId) return "keep-draft";
    const description = prompt.trim();
    if (!attempt && (!description || promptLength(description) > PROMPT_MAX_LENGTH || !source || !billing)) return "keep-draft";
    // Snapshot both choices before upload. Retrying uses only the original request.
    const selectedLayout = selectionOf(selection);
    const selectedBilling = billing?.source === "user" ? immutableImageBilling(billing) : undefined;
    sending.current = controller;
    let storedForRetry = false;

    try {
      if (!attempt && source && description) {
        let selected: ImageEditSource;
        if ("file" in source) {
          setState(previous => ({ ...previous, busy: "uploading", attempt: null, error: null }));
          const uploaded = await boundedImageRequest(REQUEST_TIMEOUT_MS, signal => imageAPI.uploadAsset(projectId, source.file, undefined, signal), controller.signal);
          if (!active()) return "keep-draft";
          if (!uploaded.assetId || (uploaded.projectId && uploaded.projectId !== projectId)) throw new Error("Unexpected source image");
          selected = { sourceAssetId: uploaded.assetId };
          if (payment) {
            // A quote must bind a persisted source. Upload alone never starts an edit.
            payment.onUpload(selected);
            setState(previous => ({ ...previous, busy: null }));
            return "keep-draft";
          }
        } else selected = source;
        attempt = { request: {
          ...selected, ...selectedLayout, prompt: description, idempotencyKey: crypto.randomUUID(),
          ...(payment?.token && { quoteToken: payment.token }),
          ...(selectedBilling ? { imageBilling: selectedBilling } : {}),
        } };
      }
      if (!attempt) return "keep-draft";
      const request = attempt.request;
      storedForRetry = saveAttempt(key, attempt);
      setState({ busy: "submitting", job: unknownJob, attempt, error: null });
      const job = await boundedImageRequest(REQUEST_TIMEOUT_MS, signal => editImage(projectId, artifactId, request, signal), controller.signal);
      if (!active()) return "keep-draft";
      checkJob(job, projectId, artifactId, { idempotencyKey: request.idempotencyKey });
      const nextAttempt = { request, jobId: job.jobId };
      saveAttempt(key, isPending(job) ? nextAttempt : null);
      setState({ busy: null, job, attempt: nextAttempt, error: null });
      return "accepted";
    } catch (error) {
      if (!active()) return "keep-draft";
      const code = error instanceof APIError ? error.code : undefined;
      const rejected = error instanceof APIError && ([400, 401, 403, 404, 409, 413, 415, 422].includes(error.status) ||
        (error.status === 503 && code === "provider_unavailable"));
      if (!attempt || rejected) saveAttempt(key, null);
      if (isQuoteError(code)) refreshWallet();
      const reason = isQuoteError(code) ? "quoteRejected" : code === "image_credential_not_found" ? "credentialUnavailable" :
        code === "provider_unavailable" ? "providerUnavailable" : "submitFailed";
      setState(previous => ({ ...previous, busy: null, attempt: rejected ? null : attempt,
        error: !attempt ? "uploadFailed" : rejected ? reason : "unconfirmed" }));
      return attempt && !rejected && storedForRetry ? "recoverable" : "keep-draft";
    } finally {
      if (sending.current === controller) sending.current = null;
    }
  }

  async function retryStatus() {
    if (state.busy || sending.current) return;
    if (pollJobId) {
      setState(previous => ({ ...previous, error: null }));
      setPoll(previous => previous + 1);
      return;
    }
    if (unknownJob) {
      const current = context.current;
      if (!current || !artifactId || sessionScope === null || state.error === "unconfirmed") return;
      const { controller } = current;
      const active = () => !controller.signal.aborted && sessionIdentity.getSnapshot().epoch === sessionScope;
      if (!active()) return;
      sending.current = controller;
      setState(previous => ({ ...previous, busy: "checking", error: null }));
      try {
        // Read this exact job; never submit a provider request to check it.
        const job = await boundedImageRequest(defaultDeadlines.pollMs, signal => getImageEditStatus(unknownJob.jobId, signal), controller.signal);
        if (!active()) return;
        checkJob(job, projectId, artifactId, { jobId: unknownJob.jobId, idempotencyKey: unknownJob.idempotencyKey });
        setState(previous => ({ ...previous, busy: null, job: { ...selectionOf(previous.job ?? {}), ...job, prompt: job.prompt ?? previous.job?.prompt } }));
      } catch {
        if (active()) setState(previous => ({ ...previous, busy: null, error: "statusFailed" }));
      } finally {
        if (sending.current === controller) sending.current = null;
      }
      return;
    }
    setState(initialState);
    setLookup(previous => previous + 1);
  }

  return { ...state, pending, submit, retryStatus, unknownJob, projectId, artifactId };
}
