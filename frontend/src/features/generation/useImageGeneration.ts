"use client";

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { getMe } from "@/features/auth/api";
import { sessionIdentity } from "@/features/auth/session-identity";
import { versionCache } from "@/features/data-versions/cache";
import { getProject } from "@/features/projects/api";
import type { Project } from "@/features/projects/types";
import { createDocumentAPI, documentAPI, DocumentAPIError } from "@/features/editor/api/documents";
import type { DocumentSpec, ImageElement } from "@/features/editor/types";
import { createImageAPI, imageAPI, type JobResponse, type JobStatusResponse } from "@/features/images/api";
import { createArtifactFetch } from "@/lib/api/artifact-fetch";
import { apiClient } from "@/lib/api/client";
import { useToast } from "@/components/ui/toast";
import { generationDraftKey } from "@/lib/constants/generation";
import { readPromptDraft } from "@/lib/generation-draft";
import { createTimedRequest } from "@/lib/api/request";
import type { GenerationAttempt as Attempt } from "@/types/generation";
import { boundedImageRequest } from "@/features/images/request-lifetime";

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function errorKey(error: unknown, fallback: string) {
  const status = typeof error === "object" && error !== null && "status" in error ? error.status : undefined;
  const code = typeof error === "object" && error !== null && "code" in error ? error.code : undefined;
  if (status === 401) return "sessionExpired";
  if (status === 403 || status === 404) return "notFound";
  if (status === 409) return "documentChanged";
  if (code === "gemini_not_configured") return "enhanceUnavailable";
  if (code === "poll_timed_out") return "pollTimedOut";
  return fallback;
}

function committed(previous: DocumentSpec, next: DocumentSpec) {
  if (previous.documentId !== next.documentId || next.revision !== previous.revision + 1) {
    throw new DocumentAPIError(0, "invalid_response", "Unexpected document response");
  }
}

function readAttempt(value: string | null, projectId: string): Attempt | null {
  try {
    const item = JSON.parse(value ?? "null");
    if (!item || item.projectId !== projectId || typeof item.targetId !== "string" ||
        !/^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(item.targetId) ||
        typeof item.prompt !== "string" || !item.prompt.trim() || item.prompt.length > 2000 ||
        !Number.isInteger(item.baseRevision) || item.baseRevision < 1 ||
        typeof item.idempotencyKey !== "string" || !uuid.test(item.idempotencyKey) ||
        (item.jobId !== undefined && (typeof item.jobId !== "string" || !uuid.test(item.jobId)))) return null;
    return { projectId, targetId: item.targetId, prompt: item.prompt, baseRevision: item.baseRevision,
      idempotencyKey: item.idempotencyKey, jobId: item.jobId,
      providerJobId: typeof item.providerJobId === "string" ? item.providerJobId : undefined };
  } catch { return null; }
}

export function useImageGeneration(projectId: string, initialTargetId?: string, artifactId?: string, initialPrompt = "") {
  const router = useRouter();
  const notify = useToast();
  const identity = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const ownerId = useRef<string | null>(null);
  const [verifiedSession, setVerifiedSession] = useState<{ epoch: number | null; userId: string | null }>({ epoch: null, userId: null });
  const verifiedEpoch = verifiedSession.epoch;
  const sessionReady = verifiedEpoch === identity.epoch && verifiedSession.userId === identity.userId && Boolean(identity.userId);
  const clients = useMemo(() => {
    if (!artifactId) return { document: documentAPI, image: imageAPI };
    const request = createArtifactFetch(projectId, artifactId);
    return { document: createDocumentAPI(request), image: createImageAPI(request) };
  }, [projectId, artifactId]);
  const [project, setProject] = useState<Project | null>(null);
  const [document, setDocument] = useState<DocumentSpec | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [prompt, setPrompt] = useState(initialPrompt);
  const [savedPrompt, setSavedPrompt] = useState(initialPrompt);
  const [savingPrompt, setSavingPrompt] = useState(false);
  const [draftError, setDraftError] = useState(false);
  const [saveRetry, setSaveRetry] = useState(0);
  const promptWrites = useRef<Promise<void>>(Promise.resolve());
  const [originalPrompt, setOriginalPrompt] = useState<string | null>(null);
  const [targetId, setTargetId] = useState("");
  const [attempt, setAttempt] = useState<Attempt | null>(null);
  const currentAttempt = useRef<Attempt | null>(null);
  const storageKey = useRef<string | null>(null);
  const pendingFrame = useRef<string | null>(null);
  const operation = useRef<AbortController | null>(null);
  const mounted = useRef(false);
  const version = useRef(0);
  const [busy, setBusy] = useState<"generate" | "enhance" | "apply" | null>(null);
  const [job, setJob] = useState<JobStatusResponse | null>(null);
  const [polling, setPolling] = useState(false);
  const [pollError, setPollError] = useState<string | null>(null);
  const [pollRetry, setPollRetry] = useState(0);
  const [actionError, setActionError] = useState<string | null>(null);
  const [appliedJob, setAppliedJob] = useState<string | null>(null);
  const [loadScope, setLoadScope] = useState({ projectId, artifactId, initialTargetId, reload, router });
  if (loadScope.projectId !== projectId || loadScope.artifactId !== artifactId || loadScope.initialTargetId !== initialTargetId || loadScope.reload !== reload || loadScope.router !== router) {
    setLoadScope({ projectId, artifactId, initialTargetId, reload, router });
    setLoading(true);
    setLoadError(null);
    setBusy(null);
    setAttempt(null);
    setJob(null);
    setDocument(null);
    setProject(null);
    setPollError(null);
    setActionError(null);
    setOriginalPrompt(null);
    setPrompt("");
    setSavedPrompt(""); setSavingPrompt(false); setDraftError(false);
    setTargetId("");
    setAppliedJob(null);
  }
  const jobId = attempt?.jobId;
  const [pollScope, setPollScope] = useState({ jobId, projectId, pollRetry, notify, epoch: identity.epoch });
  if (pollScope.jobId !== jobId || pollScope.projectId !== projectId || pollScope.pollRetry !== pollRetry || pollScope.notify !== notify || pollScope.epoch !== identity.epoch) {
    setPollScope({ jobId, projectId, pollRetry, notify, epoch: identity.epoch });
    setJob(null);
    setPolling(Boolean(jobId && sessionReady));
    setPollError(null);
  }

  function remember(next: Attempt) {
    currentAttempt.current = next;
    setAttempt(next);
    try { if (storageKey.current) sessionStorage.setItem(storageKey.current, JSON.stringify(next)); } catch { /* Storage may be unavailable. */ }
  }

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    let epoch = sessionIdentity.getSnapshot().epoch;
    return sessionIdentity.subscribe(() => {
      const next = sessionIdentity.getSnapshot();
      if (next.epoch === epoch) return;
      epoch = next.epoch;
      operation.current?.abort("session_changed");
      operation.current = null;
      setBusy(null);
      setSavingPrompt(false);
      setActionError("sessionExpired");
      if (next.userId && ownerId.current && next.userId !== ownerId.current) {
        setPrompt(""); setSavedPrompt(""); setDocument(null); setProject(null);
        setAttempt(null); setJob(null); setReload(value => value + 1);
      }
    });
  }, []);

  useEffect(() => {
    let active = true;
    const currentVersion = version;
    ++version.current;
    operation.current = null;
    currentAttempt.current = null;
    storageKey.current = null;
    pendingFrame.current = null;
    const request = createTimedRequest();
    async function load() {
      try {
        const user = await getMe(request.signal);
        if (!active) return;
        request.signal.throwIfAborted();
        const epoch = sessionIdentity.getSnapshot().epoch;
        ownerId.current = user.id;
        setVerifiedSession({ epoch, userId: user.id });
        const [projectResult, documentResult] = await Promise.allSettled([
          getProject(projectId, request.signal), clients.document.load(projectId, request.signal),
        ]);
        if (!active || sessionIdentity.getSnapshot().epoch !== epoch) return;
        request.signal.throwIfAborted();
        if (projectResult.status === "rejected") throw projectResult.reason;
        if (documentResult.status === "rejected") throw documentResult.reason;
        const projectData = projectResult.value;
        const spec = documentResult.value;
        setProject(projectData);
        setDocument(spec);
        storageKey.current = `infocraft:generation:${user.id}:${projectId}${artifactId ? `:${artifactId}` : ""}`;
        let cached: Attempt | null = null;
        try { cached = readAttempt(sessionStorage.getItem(storageKey.current), projectId); } catch { /* Keep the form usable. */ }
        if (artifactId) {
          const base = `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts/${encodeURIComponent(artifactId)}`;
          const [metadata, latest] = await Promise.all([
            apiClient<{ artifact: { prompt: string } }>(base, { signal: request.signal }),
            apiClient<{ job: (JobStatusResponse & { idempotencyKey: string; prompt: string; providerJobId?: string }) | null }>(`${base}/jobs/latest`, { signal: request.signal }),
          ]);
          if (!active || sessionIdentity.getSnapshot().epoch !== epoch) return;
          request.signal.throwIfAborted();
          setPrompt(metadata.artifact.prompt);
          setSavedPrompt(metadata.artifact.prompt);
          if (latest.job && (!cached || cached.jobId)) {
            const last = latest.job;
            cached = { projectId, targetId: last.targetId, baseRevision: last.baseRevision, prompt: last.prompt,
              idempotencyKey: last.idempotencyKey, jobId: last.jobId, providerJobId: last.providerJobId };
          }
        }
        if (cached) {
          currentAttempt.current = cached;
          setAttempt(cached);
          if (!artifactId || !cached.jobId) setPrompt(cached.prompt);
          setTargetId(cached.targetId);
        } else {
          try {
            const draftKey = generationDraftKey(user.id, projectId);
            const draft = readPromptDraft(sessionStorage.getItem(draftKey));
            if (draft) {
              setPrompt(draft.prompt);
              sessionStorage.removeItem(draftKey);
            }
          } catch { /* A landing draft is optional; the form remains usable. */ }
          const selected = spec.elements.find(element => element.id === initialTargetId && element.kind === "image") ?? (artifactId ? spec.elements.find(element => element.kind === "image" && !element.locks.content) : undefined);
          setTargetId(selected && !selected.locks.content ? selected.id : "");
        }
      } catch (error) {
        if (!active) return;
        const key = errorKey(error, "loadFailed");
        setLoadError(key);
        if (key === "sessionExpired") {
          const destination = artifactId ? `/projects/${projectId}/artifacts/${artifactId}` : `/projects/${projectId}/generate` + (initialTargetId ? `?target=${encodeURIComponent(initialTargetId)}` : "");
          router.replace(`/login?next=${encodeURIComponent(destination)}`);
        }
      } finally {
        request.finish();
        if (active) setLoading(false);
      }
    }
    void load();
    return () => { active = false; ++currentVersion.current; };
  }, [projectId, artifactId, initialTargetId, reload, router, clients]);

  const persistPrompt = useCallback(async (value: string, signal: AbortSignal) => {
    if (!artifactId) return;
    if (sessionIdentity.getSnapshot().epoch !== verifiedEpoch || !sessionIdentity.getSnapshot().userId) throw new Error("Session changed before saving prompt");
    await apiClient(`/api/v1/projects/${encodeURIComponent(projectId)}/artifacts/${encodeURIComponent(artifactId)}`, {
      method: "PATCH", body: JSON.stringify({ prompt: value }), signal,
    });
    signal.throwIfAborted();
  }, [projectId, artifactId, verifiedEpoch]);
  useEffect(() => {
    if (!artifactId || loading || prompt === savedPrompt || !sessionReady) return;
    let active = true;
    const timer = setTimeout(() => {
      setSavingPrompt(true); setDraftError(false);
      const write = promptWrites.current.catch(() => {}).then(async () => {
        const request = createTimedRequest();
        try { await persistPrompt(prompt, request.signal); } finally { request.finish(); }
      });
      promptWrites.current = write;
      void write.then(() => { if (active) setSavedPrompt(prompt); })
        .catch(() => { if (active) setDraftError(true); })
        .finally(() => { if (active) setSavingPrompt(false); });
    }, 600);
    return () => { active = false; clearTimeout(timer); };
  }, [artifactId, loading, prompt, savedPrompt, persistPrompt, saveRetry, sessionReady]);

  useEffect(() => {
    if (!jobId || !sessionReady) return;
    const epoch = identity.epoch;
    const context = currentAttempt.current;
    if (!context) return;
    const scope = new AbortController();
    let stopped = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const startedAt = Date.now();
    const poll = async () => {
      const request = createTimedRequest();
      try {
        const next = await boundedImageRequest(10000, signal => clients.image.getJobStatus(jobId!, signal), AbortSignal.any([scope.signal, request.signal]));
        if (stopped || sessionIdentity.getSnapshot().epoch !== epoch) return;
        request.signal.throwIfAborted();
        if (next.jobId !== jobId || next.projectId !== projectId || next.targetId !== context.targetId ||
            next.baseRevision !== context.baseRevision || !["queued", "running", "succeeded", "failed", "cancelled"].includes(next.status) ||
            (next.artifactId !== undefined && next.artifactId !== artifactId) ||
            (next.idempotencyKey !== undefined && next.idempotencyKey !== context.idempotencyKey) ||
            (next.status === "succeeded" && (!next.resultAssetId || !uuid.test(next.resultAssetId)))) {
          throw new Error("Unexpected job response");
        }
        setJob(next);
        if (next.status === "succeeded" || next.status === "failed" || next.status === "cancelled") {
          setPolling(false);
          const msg = next.errorCode === "provider_outcome_unknown"
            ? "generation.providerOutcomeUnknown"
            : (next.status === "succeeded" ? "generation.readyToast" : "generation.generationFailed");
          notify({ id: `generation:${projectId}`, kind: next.status === "succeeded" ? "success" : "error",
            message: msg });
        } else {
          if (Date.now() - startedAt > 180000) throw Object.assign(new Error("Polling timed out"), { code: "poll_timed_out" });
          timer = setTimeout(() => { void poll(); }, 1500);
        }
      } catch (error) {
        if (stopped || sessionIdentity.getSnapshot().epoch !== epoch) return;
        const key = errorKey(error, "pollFailed");
        setPollError(key);
        setPolling(false);
        notify({ id: `generation:${projectId}`, kind: "error", message: `generation.${key}` });
      } finally { request.finish(); }
    };
    void poll();
    return () => { stopped = true; scope.abort("scope_changed"); clearTimeout(timer); };
  }, [jobId, projectId, artifactId, pollRetry, notify, clients, identity.epoch, sessionReady]);

  async function run(kind: "generate" | "enhance" | "apply", action: (signal: AbortSignal, isCurrent: () => boolean, onCommitted: typeof committed) => Promise<void>, fallback: string) {
    if (!mounted.current || operation.current || loading || !sessionReady) return false;
    const currentVersion = version.current;
    const identity = sessionIdentity.getSnapshot();
    const isCurrent = () => mounted.current && version.current === currentVersion && sessionIdentity.getSnapshot().epoch === identity.epoch;
    const controller = new AbortController();
    operation.current = controller;
    setBusy(kind);
    setActionError(null);
    const timeout = window.setTimeout(() => controller.abort("timeout"), 45000);
    try {
      await action(controller.signal, isCurrent, (previous, next) => {
        committed(previous, next);
        // The editor's store listener is unmounted in studio. Notify on each
        // committed write, even if the subsequent provider request fails.
        if (isCurrent() && identity.userId && !controller.signal.aborted) {
          versionCache.invalidateList({ userId: identity.userId, projectId, artifactId: artifactId ?? null, sessionEpoch: identity.epoch });
        }
      });
      return isCurrent() && !controller.signal.aborted;
    } catch (error) {
      if (!isCurrent()) return false;
      const key = errorKey(error, fallback);
      setActionError(key);
      notify({ id: `generation:${projectId}`, kind: "error", message: `generation.${key}` });
      return false;
    } finally {
      window.clearTimeout(timeout);
      if (operation.current === controller) operation.current = null;
      if (isCurrent()) setBusy(null);
    }
  }

  async function generate() {
    if (!prompt.trim() || prompt.length > 2000 || loading || polling || pollError) return;
    await run("generate", async (signal, isCurrent, onCommitted) => {
      let request = currentAttempt.current;
      if (!request || request.jobId) {
        if (artifactId) { await promptWrites.current.catch(() => {}); await persistPrompt(prompt, signal); if (!isCurrent()) return; setSavedPrompt(prompt); }
        let spec = await clients.document.load(projectId, signal);
        if (!isCurrent()) return;
        signal.throwIfAborted();
        let selected = targetId;
        if (!selected) {
          const id = pendingFrame.current ?? `illustration-${crypto.randomUUID()}`;
          pendingFrame.current = id;
          const existing = spec.elements.find(element => element.id === id);
          if (!existing) {
            const size = Math.min(512, spec.canvas.width, spec.canvas.height);
            const frame: ImageElement = { id, kind: "image", assetId: null, fit: "contain", altText: Array.from(prompt.trim()).slice(0, 100).join(""),
              frame: { x: Math.floor((spec.canvas.width - size) / 2), y: Math.floor((spec.canvas.height - size) / 2), width: size, height: size },
              locks: { position: false, size: false, content: false } };
            const next = await clients.document.save(projectId, { ...spec, elements: [...spec.elements, frame] }, signal);
            if (!isCurrent()) return;
            signal.throwIfAborted();
            onCommitted(spec, next);
            spec = next;
          }
          selected = id;
        }
        const target = spec.elements.find(element => element.id === selected);
        if (!target || target.kind !== "image" || target.locks.content) {
          throw new DocumentAPIError(409, "target_changed", "Target unavailable");
        }
        if (!isCurrent()) return;
        signal.throwIfAborted();
        setDocument(spec);
        setTargetId(selected);
        request = { projectId, targetId: selected, baseRevision: spec.revision, prompt: prompt.trim(), idempotencyKey: crypto.randomUUID() };
        setJob(null);
        setAppliedJob(null);
        remember(request);
      }
      let response: JobResponse;
      try {
        response = await boundedImageRequest(15000, requestSignal => clients.image.generateImage(projectId, {
          targetId: request.targetId, baseRevision: request.baseRevision, prompt: request.prompt, idempotencyKey: request.idempotencyKey,
        }, requestSignal), signal);
      } catch (error) {
        // A definitive rejection is editable; an uncertain network/5xx result
        // must retain the exact request and key until its outcome is known.
        const status = typeof error === "object" && error !== null && "status" in error ? error.status : undefined;
        if (isCurrent() && !signal.aborted && typeof status === "number" && [400, 403, 404, 409, 422].includes(status)) {
          currentAttempt.current = null;
          setAttempt(null);
          try { if (storageKey.current) sessionStorage.removeItem(storageKey.current); } catch { /* Storage may be unavailable. */ }
        }
        throw error;
      }
      if (!isCurrent()) return;
      signal.throwIfAborted();
      if (!uuid.test(response.jobId) || response.projectId !== projectId || response.targetId !== request.targetId || response.baseRevision !== request.baseRevision ||
          !["queued", "running", "succeeded", "failed", "cancelled"].includes(response.status) ||
          (response.artifactId !== undefined && response.artifactId !== artifactId) ||
          (response.idempotencyKey !== undefined && response.idempotencyKey !== request.idempotencyKey)) {
        throw new Error("Unexpected generation response");
      }
      setAppliedJob(null);
      setJob(null);
      remember({ ...request, jobId: response.jobId, providerJobId: response.providerJobId });
    }, "submitFailed");
  }

  async function enhance() {
    if (!prompt.trim() || polling || pollError || (attempt && !attempt.jobId)) return;
    await run("enhance", async (signal, isCurrent) => {
      const response = await boundedImageRequest(15000, requestSignal => clients.image.enhancePrompt(projectId, prompt.trim(), requestSignal), signal);
      if (!isCurrent()) return;
      signal.throwIfAborted();
      if (typeof response.enhancedPrompt !== "string" || !response.enhancedPrompt.trim() || response.enhancedPrompt.length > 2000) {
        throw new Error("Unexpected enhancement response");
      }
      setOriginalPrompt(prompt);
      setPrompt(response.enhancedPrompt);
      notify({ id: `generation:${projectId}`, kind: "success", message: "generation.enhancedToast" });
    }, "enhanceFailed");
  }

  async function apply() {
    const context = currentAttempt.current;
    if (!context?.jobId || !job?.resultAssetId || job.status !== "succeeded" || targetId !== context.targetId) return false;
    return run("apply", async (signal, isCurrent, onCommitted) => {
      const latest = await clients.document.load(projectId, signal);
      if (!isCurrent()) return;
      signal.throwIfAborted();
      const target = latest.elements.find(element => element.id === context.targetId);
      if (!target || target.kind !== "image" || target.locks.content) {
        throw new DocumentAPIError(409, "target_changed", "Target unavailable");
      }
      let saved = latest;
      if (target.assetId !== job.resultAssetId) {
        if (latest.revision !== context.baseRevision) throw new DocumentAPIError(409, "revision_conflict", "Document changed");
        saved = await clients.document.save(projectId, { ...latest, elements: latest.elements.map(element =>
          element.id === target.id && element.kind === "image" ? { ...element, assetId: job.resultAssetId! } : element) }, signal);
        if (!isCurrent()) return;
        signal.throwIfAborted();
        onCommitted(latest, saved);
        if (!saved.elements.some(element => element.id === target.id && element.kind === "image" && element.assetId === job.resultAssetId)) {
          throw new Error("Unexpected applied image response");
        }
      }
      if (!isCurrent()) return;
      signal.throwIfAborted();
      setDocument(saved);
      setAppliedJob(context.jobId ?? null);
      notify({ id: `generation:${projectId}`, kind: "success", message: "generation.appliedToast" });
    }, "applyFailed");
  }

  return { project, document, sessionReady, loading, loadError, refresh: () => setReload(value => value + 1),
    promptDirty: Boolean(artifactId && prompt !== savedPrompt), savingPrompt, draftError, retrySavePrompt: () => setSaveRetry(value => value + 1),
    prompt, setPrompt, originalPrompt, undoEnhance: () => { if (originalPrompt !== null) setPrompt(originalPrompt); setOriginalPrompt(null); },
    targetId, setTargetId: (id: string) => { pendingFrame.current = null; setTargetId(id); },
    attempt, job, busy, polling, pollError, retryPolling: () => setPollRetry(value => value + 1), actionError,
    applied: Boolean(job && (appliedJob === job.jobId || document?.elements.some(element =>
      element.id === job.targetId && element.kind === "image" && element.assetId === job.resultAssetId))),
    generate, enhance, apply };
}
