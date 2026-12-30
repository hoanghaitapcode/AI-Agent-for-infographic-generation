"use client";

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { POSTER_PROMPT_HEADER } from "./poster/layout";
import { readImageDraft, selectionOf, type ImageDraft } from "./layoutPrompt";
import { getMe } from "@/features/auth/api";
import { sessionIdentity } from "@/features/auth/session-identity";
import { versionCache } from "@/features/data-versions/cache";
import { getProject } from "@/features/projects/api";
import type { Project } from "@/features/projects/types";
import { UUID_PATTERN, type Artifact } from "@/features/artifacts/types";
import { getArtifact, updateArtifact } from "@/features/artifacts/api";
import { createDocumentAPI, documentAPI, DocumentAPIError } from "@/features/editor/api/documents";
import type { DocumentSpec, ImageElement } from "@/features/editor/types";
import { applyImageVersion, createImageAPI, getLatestImageGeneration, imageAPI, type GenerateOptions, type ImageVersion, type JobStatusResponse } from "@/features/images/api";
import { createArtifactFetch } from "@/lib/api/artifact-fetch";
import { useToast } from "@/components/ui/toast";
import { isQuoteError } from "@/features/billing/api";
import { refreshWallet } from "@/features/billing/wallet";
import { generationDraftKey, promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import { readPromptDraft } from "@/lib/generation-draft";
import { createTimedRequest } from "@/lib/api/request";
import type { GenerationAttempt as Attempt } from "@/types/generation";
import { imageBillingSessionScope, immutableImageBilling, parseImageBilling } from "@/features/image-billing/payload";
import { boundedImageRequest } from "@/features/images/request-lifetime";
import { createImageGenerationWorkflow, isDefinitiveImageSubmitError, type FrozenAttempt } from "@/features/images/workflow";

export const designPreparationErrors = [
  "design_analysis_unavailable", "design_content_invalid", "design_prompt_too_long",
] as const;

function errorKey(error: unknown, fallback: string) {
  const status = typeof error === "object" && error !== null && "status" in error ? error.status : undefined;
  const code = typeof error === "object" && error !== null && "code" in error ? error.code : undefined;
  if (status === 400 && code === "design_content_invalid") return "designPreparation.design_content_invalid.help";
  if (status === 401) return "sessionExpired";
  if (status === 403 || status === 404) return "notFound";
  if (typeof code === "string" && isQuoteError(code)) return "quoteRejected";
  if (status === 409) return "documentChanged";
  if (code === "gemini_not_configured") return "enhanceUnavailable";
  if (code === "poll_timed_out" || code === "budget") return "pollTimedOut";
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
        typeof item.prompt !== "string" || !item.prompt.trim() || promptLength(item.prompt) > PROMPT_MAX_LENGTH ||
        (item.contentMode !== undefined && item.contentMode !== "quick" && item.contentMode !== "guided") ||
        (item.contentMode === "guided" && (!Number.isSafeInteger(item.contentVersion) || item.contentVersion < 1)) ||
        (item.locale !== undefined && item.locale !== "vi" && item.locale !== "en") ||
        (item.analysisId !== undefined && (typeof item.analysisId !== "string" || !UUID_PATTERN.test(item.analysisId))) ||
        !Number.isInteger(item.baseRevision) || item.baseRevision < 1 ||
        typeof item.idempotencyKey !== "string" || !UUID_PATTERN.test(item.idempotencyKey) ||
        (item.jobId !== undefined && (typeof item.jobId !== "string" || !UUID_PATTERN.test(item.jobId)))) return null;
    const imageBilling = item.imageBilling === undefined ? undefined : parseImageBilling(item.imageBilling);
    // Invalid billing must never turn an uncertain personal job into a platform retry.
    if (imageBilling === null) return null;
    return { projectId, targetId: item.targetId, prompt: item.prompt, ...selectionOf(item), baseRevision: item.baseRevision,
      idempotencyKey: item.idempotencyKey, jobId: item.jobId,
      locale: item.locale, analysisId: item.analysisId, contentMode: item.contentMode, contentVersion: item.contentVersion,
      providerJobId: typeof item.providerJobId === "string" ? item.providerJobId : undefined,
      size: typeof item.size === "string" ? item.size : undefined,
      quality: typeof item.quality === "string" ? item.quality : undefined,
      ...(imageBilling ? { imageBilling } : {}) };
  } catch { return null; }
}

function toAttempt(frozen: FrozenAttempt): Attempt {
  return {
    projectId: frozen.projectId,
    targetId: frozen.targetId,
    prompt: frozen.prompt, ...selectionOf(frozen),
    baseRevision: frozen.baseRevision,
    idempotencyKey: frozen.idempotencyKey,
    jobId: frozen.jobId,
    providerJobId: frozen.providerJobId,
    size: frozen.size,
    quality: frozen.quality,
    locale: frozen.locale,
    analysisId: frozen.analysisId,
    quoteToken: frozen.jobId ? undefined : frozen.quoteToken,
    contentMode: frozen.contentMode, contentVersion: frozen.contentVersion,
    ...(frozen.imageBilling ? { imageBilling: frozen.imageBilling } : {}),
  };
}

export function useImageGeneration(
  projectId: string,
  initialTargetId?: string,
  artifactId?: string,
  initialPrompt = "",
  initialData?: { project?: Project; artifact?: Artifact; document?: DocumentSpec }
) {
  const { replace } = useRouter();
  const initial = useRef(initialData);
  const notify = useToast();
  const identity = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const ownerId = useRef<string | null>(null);
  const loadedOwner = useRef<string | null>(null);
  const loadingRequest = useRef<ReturnType<typeof createTimedRequest> | null>(null);
  const resumeAttempt = useRef(false);
  const [verifiedSession, setVerifiedSession] = useState<{ epoch: number | null; userId: string | null }>({ epoch: null, userId: null });
  const verifiedEpoch = verifiedSession.epoch;
  const sessionReady = verifiedEpoch === identity.epoch && verifiedSession.userId === identity.userId && Boolean(identity.userId);
  const clients = useMemo(() => {
    if (!artifactId) return { document: documentAPI, image: imageAPI };
    const request = createArtifactFetch(projectId, artifactId);
    return { document: createDocumentAPI(request), image: createImageAPI(request) };
  }, [projectId, artifactId]);
  const [project, setProject] = useState<Project | null>(initialData?.project ?? null);
  const [document, setDocument] = useState<DocumentSpec | null>(initialData?.document ?? null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [imageDraft, setImageDraft] = useState(() => readImageDraft({ prompt: initialPrompt }));
  const [savedDraft, setSavedDraft] = useState(imageDraft);
  const { prompt } = imageDraft;
  const setPrompt = (value: string) => setImageDraft(current => ({ ...current, prompt: value }));
  const dirty = imageDraft.styleId !== savedDraft.styleId || prompt !== savedDraft.prompt || imageDraft.layoutId !== savedDraft.layoutId || imageDraft.variantId !== savedDraft.variantId;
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
  const [actionError, setActionError] = useState<string | null>(null);
  const [billingError, setBillingError] = useState<"credential" | "provider" | null>(null);
  const accountScopeKey = sessionReady ? imageBillingSessionScope(identity) : null;
  const [appliedJob, setAppliedJob] = useState<string | null>(null);
  const [loadScope, setLoadScope] = useState({ projectId, artifactId, initialTargetId, reload, replace });
  if (loadScope.projectId !== projectId || loadScope.artifactId !== artifactId || loadScope.initialTargetId !== initialTargetId || loadScope.reload !== reload || loadScope.replace !== replace) {
    setLoadScope({ projectId, artifactId, initialTargetId, reload, replace });
    setLoading(true);
    setLoadError(null);
    setBusy(null);
    setAttempt(null);
    setJob(null);
    setDocument(null);
    setProject(null);
    setPollError(null);
    setActionError(null);
    setBillingError(null);
    setOriginalPrompt(null);
    setImageDraft({ prompt: "" });
    setSavedDraft({ prompt: "" }); setSavingPrompt(false); setDraftError(false);
    setTargetId("");
    setAppliedJob(null);
  }

  // Shared sequencing: submit / poll / apply live in the workflow.
  // Document apply lives in a callback (not the store constructor) so render
  // only wires effects; currentAttempt is read when apply actually runs.
  const applyToDocument = useCallback(async (args: { assetId: string; targetId: string; signal: AbortSignal }) => {
    const { assetId, targetId: target, signal } = args;
    const context = currentAttempt.current;
    const latest = await clients.document.load(projectId, signal);
    const targetEl = latest.elements.find(element => element.id === target);
    if (!targetEl || targetEl.kind !== "image" || targetEl.locks.content) {
      return { success: false as const, reason: "element_missing" as const, status: 409 };
    }
    if (targetEl.assetId === assetId && !targetEl.imageVersionId) return { success: true as const, assetId };
    if (context && latest.revision !== context.baseRevision) {
      return { success: false as const, reason: "revision_changed" as const, status: 409 };
    }
    const saved = await clients.document.save(projectId, { ...latest, elements: latest.elements.map(element =>
      element.id === targetEl.id && element.kind === "image" ? { ...element, assetId, imageVersionId: undefined } : element) }, signal);
    if (!saved.elements.some(element => element.id === targetEl.id && element.kind === "image" && element.assetId === assetId)) {
      return { success: false as const, reason: "update_failed" as const };
    }
    committed(latest, saved);
    const identitySnapshot = sessionIdentity.getSnapshot();
    if (identitySnapshot.userId && !signal.aborted) {
      versionCache.invalidateList({ userId: identitySnapshot.userId, projectId, artifactId: artifactId ?? null, sessionEpoch: identitySnapshot.epoch });
    }
    setDocument(saved);
    return { success: true as const, assetId };
  }, [clients, projectId, artifactId]);

  const workflow = useMemo(() => createImageGenerationWorkflow({
    api: {
      generateImage: (id, req, signal) => clients.image.generateImage(id, req, signal),
      getJobStatus: (id, signal) => clients.image.getJobStatus(id, signal),
      enhancePrompt: (id, p, signal) => clients.image.enhancePrompt(id, p, signal),
    },
    // Real commit adapter is installed in the effect below (never used before then).
    commit: { apply: () => Promise.resolve({ success: false as const, reason: "update_failed" as const }) },
  }), [clients]);

  useEffect(() => {
    workflow.configure({
      api: {
        generateImage: (id, req, signal) => clients.image.generateImage(id, req, signal),
        getJobStatus: (id, signal) => clients.image.getJobStatus(id, signal),
        enhancePrompt: (id, p, signal) => clients.image.enhancePrompt(id, p, signal),
      },
      commit: { apply: applyToDocument },
    });
  }, [workflow, clients, applyToDocument]);

  useEffect(() => () => { workflow.cancelPending(); }, [workflow]);

  const remember = useCallback((next: Attempt | null) => {
    currentAttempt.current = next;
    setAttempt(next);
    try {
      if (storageKey.current) {
        // Reload can recover an existing job by key. Creating a new one requires fresh consent.
        if (next) sessionStorage.setItem(storageKey.current, JSON.stringify({ ...next, quoteToken: undefined }));
        else sessionStorage.removeItem(storageKey.current);
      }
    } catch { /* Storage may be unavailable. */ }
  }, []);

  // Mirror workflow state → studio UI (single subscription; no per-field loops).
  useEffect(() => workflow.subscribe(state => {
    if (!mounted.current) return;
    setJob(state.job);
    setPolling(state.phase === "polling");
    if (state.attempt) remember(toAttempt(state.attempt));
    else if (attempt && state.phase === "idle" && state.error) { /* keep attempt on submit error for retry */ }
    if (state.error?.kind === "poll") {
      const key = errorKey({ code: state.error.code, status: state.error.status }, "pollFailed");
      setPollError(key);
      setPolling(false);
      notify({ id: `generation:${projectId}`, kind: "error", message: `generation.${key}` });
    } else if (state.phase === "polling") {
      setPollError(null);
    }
    if (state.phase === "ready" && state.job && state.job.status === "succeeded" && state.job.jobId) {
      setPolling(false);
      notify({
        id: `generation:${projectId}`,
        kind: "success",
        message: state.job.errorCode === "provider_outcome_unknown" ? "generation.providerOutcomeUnknown" : "generation.readyToast",
      });
    } else if (state.phase === "failed" && state.job && (state.job.status === "failed" || state.job.status === "cancelled")) {
      setPolling(false);
      const preparation = designPreparationErrors.find(code => code === state.job?.errorCode);
      notify({
        id: `generation:${projectId}`,
        kind: "error",
        title: preparation ? `generation.designPreparation.${preparation}.title` : undefined,
        message: preparation ? `generation.designPreparation.${preparation}.help` : "generation.generationFailed",
      });
    }
    if (state.appliedJobId) setAppliedJob(state.appliedJobId);
  }), [workflow, notify, projectId, remember, attempt]);

  // The selected frame is for the next request. A tracked job keeps its own frame and revision.
  const workflowTargetId = attempt?.targetId ?? targetId;
  const workflowBaseRevision = attempt?.baseRevision ?? document?.revision ?? 1;
  useEffect(() => {
    const scope = sessionReady && workflowTargetId
      ? { projectId, artifactId, targetId: workflowTargetId, baseRevision: workflowBaseRevision, sessionEpoch: identity.epoch }
      : null;
    workflow.setScope(scope);
    if (scope && resumeAttempt.current) {
      resumeAttempt.current = false;
      if (currentAttempt.current) {
        const frozen = { ...currentAttempt.current, artifactId: artifactId ?? null };
        workflow.seed(frozen);
        if (frozen.jobId) workflow.recover(frozen, scope.sessionEpoch);
      }
    }
  }, [workflow, sessionReady, projectId, artifactId, workflowTargetId, workflowBaseRevision, identity.epoch]);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; workflow.cancelPending(); };
  }, [workflow]);

  useEffect(() => {
    let previous = sessionIdentity.getSnapshot();
    let interruptedLoad = false;
    return sessionIdentity.subscribe(() => {
      const next = sessionIdentity.getSnapshot();
      const changedEpoch = next.epoch !== previous.epoch;
      if (!changedEpoch && next.userId === previous.userId) return;
      previous = next;
      if (changedEpoch) {
        workflow.invalidateSession(next.epoch);
        operation.current?.abort("session_changed");
        operation.current = null;
        if (loadingRequest.current && (!next.userId || (ownerId.current && next.userId !== ownerId.current))) {
          interruptedLoad = true;
          loadingRequest.current.cancel("session_changed");
        }
        setBusy(null);
        setSavingPrompt(false);
        setActionError("sessionExpired");
        setBillingError(null);
      }
      if (!next.userId) return;
      if (next.userId === loadedOwner.current) {
        resumeAttempt.current = Boolean(currentAttempt.current);
        setVerifiedSession({ epoch: next.epoch, userId: next.userId });
        setActionError(null);
      } else if (interruptedLoad || (ownerId.current && next.userId !== ownerId.current)) {
        interruptedLoad = false;
        setReload(value => value + 1);
      }
    });
  }, [workflow]);

  useEffect(() => {
    let active = true;
    const currentVersion = version;
    ++version.current;
    operation.current = null;
    currentAttempt.current = null;
    storageKey.current = null;
    pendingFrame.current = null;
    loadedOwner.current = null;
    resumeAttempt.current = false;
    const request = createTimedRequest();
    loadingRequest.current = request;
    async function load() {
      const seed = reload === 0 ? initial.current : undefined;
      try {
        const user = await getMe(request.signal);
        if (!active) return;
        request.signal.throwIfAborted();
        initial.current = undefined;
        const epoch = sessionIdentity.getSnapshot().epoch;
        ownerId.current = user.id;
        setVerifiedSession({ epoch, userId: user.id });
        const [projectResult, documentResult] = await Promise.allSettled([
          seed?.project ? Promise.resolve(seed.project) : getProject(projectId, request.signal),
          seed?.document ? Promise.resolve(seed.document) : clients.document.load(projectId, request.signal),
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
          const [metadata, latest] = await Promise.all([
            seed?.artifact ? Promise.resolve({ artifact: seed.artifact }) : getArtifact(projectId, artifactId, request.signal),
            getLatestImageGeneration(projectId, artifactId, request.signal),
          ]);
          if (!active || sessionIdentity.getSnapshot().epoch !== epoch) return;
          request.signal.throwIfAborted();
          const restored = readImageDraft(metadata.artifact);
          setImageDraft(restored);
          setSavedDraft(restored);
          if (latest.job && (!cached || cached.jobId)) {
            const last = latest.job;
            const imageBilling = parseImageBilling(last.imageBilling) ??
              (cached?.jobId === last.jobId ? cached.imageBilling : undefined);
            cached = { projectId, targetId: last.targetId, baseRevision: last.baseRevision, prompt: last.prompt, ...selectionOf(last),
              idempotencyKey: last.idempotencyKey, jobId: last.jobId, providerJobId: last.providerJobId,
              size: last.size, quality: last.quality, ...(imageBilling ? { imageBilling } : {}) };
          }
        }
        if (cached) {
          currentAttempt.current = cached;
          setAttempt(cached);
          setTargetId(cached.prompt.startsWith(POSTER_PROMPT_HEADER) && spec.elements.some(element => element.id === "poster-background")
            ? "poster-background" : cached.targetId);
          // Restore all frozen request options without auto-submitting.
          const frozen = { ...cached, artifactId: artifactId ?? null };
          workflow.seed(frozen);
          if (cached.jobId) {
            // Resume tracking a known job without creating a new generation.
            workflow.recover(frozen, epoch);
          }
          if ((!artifactId || !cached.jobId) && !cached.prompt.startsWith(POSTER_PROMPT_HEADER)) setImageDraft(readImageDraft(cached));
        } else {
          try {
            const draftKey = generationDraftKey(user.id, projectId);
            const draft = readPromptDraft(sessionStorage.getItem(draftKey));
            if (draft) {
              setImageDraft({ prompt: draft.prompt });
              sessionStorage.removeItem(draftKey);
            }
          } catch { /* A landing draft is optional; the form remains usable. */ }
          const selected = spec.elements.find(element => element.id === initialTargetId && element.kind === "image") ?? (artifactId ? spec.elements.find(element => element.kind === "image" && !element.locks.content) : undefined);
          setTargetId(selected && !selected.locks.content ? selected.id : "");
        }
        loadedOwner.current = user.id;
      } catch (error) {
        if (!active || request.signal.reason === "session_changed") return;
        const key = errorKey(error, "loadFailed");
        setLoadError(key);
        if (key === "sessionExpired") {
          const destination = artifactId ? `/projects/${projectId}/artifacts/${artifactId}` : `/projects/${projectId}/generate` + (initialTargetId ? `?target=${encodeURIComponent(initialTargetId)}` : "");
          replace(`/login?next=${encodeURIComponent(destination)}`);
        }
      } finally {
        if (loadingRequest.current === request) loadingRequest.current = null;
        request.finish();
        if (active) setLoading(false);
      }
    }
    void load();
    return () => { active = false; ++currentVersion.current; request.cancel(); };
  }, [projectId, artifactId, initialTargetId, reload, replace, clients, workflow]);

  const persistPrompt = useCallback(async (value: ImageDraft, signal: AbortSignal) => {
    if (!artifactId) return;
    if (sessionIdentity.getSnapshot().epoch !== verifiedEpoch || !sessionIdentity.getSnapshot().userId) throw new Error("Session changed before saving prompt");
    await updateArtifact(projectId, artifactId, value, signal);
    signal.throwIfAborted();
  }, [projectId, artifactId, verifiedEpoch]);
  useEffect(() => {
    if (!artifactId || loading || !dirty || !sessionReady) return;
    let active = true;
    const timer = setTimeout(() => {
      setSavingPrompt(true); setDraftError(false);
      const write = promptWrites.current.catch(() => {}).then(async () => {
        const request = createTimedRequest();
        try { await persistPrompt(imageDraft, request.signal); } finally { request.finish(); }
      });
      promptWrites.current = write;
      void write.then(() => { if (active) setSavedDraft(imageDraft); })
        .catch(() => { if (active) setDraftError(true); })
        .finally(() => { if (active) setSavingPrompt(false); });
    }, 600);
    return () => { active = false; clearTimeout(timer); };
  }, [artifactId, loading, imageDraft, dirty, persistPrompt, saveRetry, sessionReady]);

  async function run(kind: "generate" | "enhance" | "apply", action: (signal: AbortSignal, isCurrent: () => boolean, onCommitted: typeof committed) => Promise<void>, fallback: string, conflictMessage = "documentChanged") {
    if (!mounted.current || operation.current || loading || !sessionReady) return false;
    const currentVersion = version.current;
    const identitySnapshot = sessionIdentity.getSnapshot();
    const isCurrent = () => mounted.current && version.current === currentVersion && sessionIdentity.getSnapshot().epoch === identitySnapshot.epoch;
    const controller = new AbortController();
    operation.current = controller;
    setBusy(kind);
    setActionError(null);
    if (kind === "generate") setBillingError(null);
    const timeout = window.setTimeout(() => controller.abort("timeout"), 45000);
    try {
      await action(controller.signal, isCurrent, (previous, next) => {
        committed(previous, next);
        if (isCurrent() && identitySnapshot.userId && !controller.signal.aborted) {
          versionCache.invalidateList({ userId: identitySnapshot.userId, projectId, artifactId: artifactId ?? null, sessionEpoch: identitySnapshot.epoch });
        }
      });
      return isCurrent() && !controller.signal.aborted;
    } catch (error) {
      if (!isCurrent()) return false;
      if (kind === "generate" && typeof error === "object" && error !== null && "code" in error) {
        if (error.code === "image_credential_not_found") {
          setBillingError("credential");
          return false;
        }
        if (error.code === "provider_unavailable" && "status" in error && error.status === 503) {
          setBillingError("provider");
          return false;
        }
      }
      const key = errorKey(error, fallback);
      const message = key === "documentChanged" ? conflictMessage : key;
      setActionError(message);
      notify({ id: `generation:${projectId}`, kind: "error", message: `generation.${message}` });
      return false;
    } finally {
      window.clearTimeout(timeout);
      if (operation.current === controller) operation.current = null;
      if (isCurrent()) setBusy(null);
    }
  }

  async function generate(options?: GenerateOptions & { background?: ImageDraft; approvedPrompt?: string; prepareOnly?: boolean }) {
    // Keep the ordinary Studio prompt and layout independent from the background job.
    const draft = options?.background ?? (options?.approvedPrompt ? { ...imageDraft, prompt: options.approvedPrompt } : imageDraft);
    const { prompt } = draft;
    const replaying = currentAttempt.current !== null && !currentAttempt.current.jobId;
    if ((!replaying && (!prompt.trim() || promptLength(prompt) > PROMPT_MAX_LENGTH)) || loading || polling || pollError) return;
    // A tracked job that has not settled owns the request slot. Checked against
    // the workflow store (not React state) so a rapid double-click or stale
    // render can never mint a second idempotency key next to a live job.
    const live = workflow.getState();
    const settled = Boolean(live.job && (live.job.status === "succeeded" || live.job.status === "failed" || live.job.status === "cancelled"));
    if (live.phase === "submitting" || live.phase === "polling" || (live.attempt?.jobId && !settled)) return;
    await run("generate", async (signal, isCurrent, onCommitted) => {
      notify({ id: `generation:${projectId}`, kind: "dismiss" });
      let request = currentAttempt.current;
      if (!request || request.jobId) {
        if (artifactId && !options?.background) { await promptWrites.current.catch(() => {}); await persistPrompt(imageDraft, signal); if (!isCurrent()) return; setSavedDraft(imageDraft); }
        let spec = await clients.document.load(projectId, signal);
        if (!isCurrent()) return;
        signal.throwIfAborted();
        if ((options?.background || options?.quoteToken) && spec.revision !== document?.revision) {
          if (options.quoteToken) setDocument(spec);
          throw new DocumentAPIError(409, "revision_conflict", "The document changed.");
        }
        let selected = options?.background
          ? spec.elements.find(element => element.kind === "image" && !element.locks.content)?.id ?? ""
          : targetId;
        if (!selected) {
          const id = pendingFrame.current ?? `illustration-${crypto.randomUUID()}`;
          pendingFrame.current = id;
          const existing = spec.elements.find(element => element.id === id);
          if (!existing) {
            const size = Math.min(512, spec.canvas.width, spec.canvas.height);
            const frame: ImageElement = { id, kind: "image", assetId: null, fit: "contain", altText: options?.background ? "Poster" : Array.from(prompt.trim()).slice(0, 100).join(""),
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
        // A blank document needs a persisted target before it can be quoted.
        if (options?.prepareOnly) return;
        request = {
          projectId,
          targetId: selected,
          baseRevision: spec.revision,
          prompt: prompt.trim(), ...selectionOf(draft),
          idempotencyKey: crypto.randomUUID(),
          quoteToken: options?.quoteToken,
          size: options?.size,
          quality: options?.quality,
          // These opt in to full-image prompt compilation. Poster prompts already
          // describe the artwork and intentionally reserve blank space for text.
          locale: options?.background ? undefined : options?.locale,
          analysisId: options?.background ? undefined : options?.analysisId,
          contentMode: options?.contentMode, contentVersion: options?.contentVersion,
          imageBilling: immutableImageBilling(options?.imageBilling),
        };
        setJob(null);
        setAppliedJob(null);
        remember(request);
      } else {
        // Uncertain retry: recover the frozen attempt through the shared workflow.
        remember(request);
      }

      // Bind the scope first: a scope change resets the workflow attempt, so the
      // seeded key must come after it or start() would mint a second one and a
      // retry of the remembered key could create a duplicate job on the server.
      workflow.setScope({ projectId, artifactId, targetId: request.targetId, baseRevision: request.baseRevision, sessionEpoch: sessionIdentity.getSnapshot().epoch });
      const frozen = { ...request, artifactId: artifactId ?? null };
      workflow.seed(frozen);
      if (frozen.jobId) {
        workflow.recover(frozen);
        return;
      }
      await workflow.start(request);
      if (!isCurrent()) return;
      const next = workflow.getState();
      if (next.error) {
        const status = next.error.status;
        if (isQuoteError(next.error.code)) refreshWallet();
        if (isDefinitiveImageSubmitError(status, next.error.code)) {
          remember(null);
        } else if (next.attempt) {
          // Uncertain outcome (timeout, connect failure, lost response): freeze
          // the key that actually went out so the explicit retry replays it
          // instead of minting another job.
          remember(toAttempt(next.attempt));
        }
        throw Object.assign(new Error(next.error.code), { status, code: next.error.code });
      }
      if (next.attempt) remember(toAttempt(next.attempt));
      setJob(next.job);
      setAppliedJob(null);
    }, "submitFailed");
  }

  async function enhance() {
    const text = prompt;
    if (!text.trim() || polling || pollError || (attempt && !attempt.jobId)) return;
    await run("enhance", async (signal, isCurrent) => {
      const response = await boundedImageRequest(15000, requestSignal => clients.image.enhancePrompt(projectId, text.trim(), requestSignal), signal);
      if (!isCurrent()) return;
      signal.throwIfAborted();
      if (typeof response.enhancedPrompt !== "string" || !response.enhancedPrompt.trim() || promptLength(response.enhancedPrompt) > PROMPT_MAX_LENGTH) {
        throw new Error("Unexpected enhancement response");
      }
      setOriginalPrompt(prompt);
      setPrompt(response.enhancedPrompt);
      notify({ id: `generation:${projectId}`, kind: "success", message: "generation.enhancedToast" });
    }, "enhanceFailed");
  }

  async function apply(selectedVersion?: ImageVersion) {
    const versionId = selectedVersion?.versionId ?? (job?.status === "succeeded" && job.targetId === targetId ? job.versionId : undefined);
    if (versionId && artifactId && document && targetId) {
      return run("apply", async (signal, isCurrent, onCommitted) => {
        const saved = await applyImageVersion(projectId, artifactId, versionId, targetId, document.revision, signal);
        if (!isCurrent()) return;
        signal.throwIfAborted();
        onCommitted(document, saved);
        setDocument(saved);
        notify({ id: `generation:${projectId}`, kind: "success", message: "generation.appliedToast" });
      }, "applyFailed", "imageHistory.conflict");
    }
    const context = currentAttempt.current;
    if (!context?.jobId || !job?.resultAssetId || job.status !== "succeeded" || targetId !== context.targetId) return false;
    return run("apply", async (signal, isCurrent) => {
      workflow.setScope({ projectId, artifactId, targetId: context.targetId, baseRevision: context.baseRevision, sessionEpoch: sessionIdentity.getSnapshot().epoch });
      const outcome = await workflow.apply({ assetId: job.resultAssetId, jobId: context.jobId, targetId: context.targetId });
      if (!isCurrent()) return;
      if (!outcome) return;
      if (!outcome.success) {
        throw Object.assign(new Error(outcome.reason), { status: outcome.status ?? 409, code: outcome.reason });
      }
      const identitySnapshot = sessionIdentity.getSnapshot();
      if (identitySnapshot.userId && !signal.aborted) {
        versionCache.invalidateList({ userId: identitySnapshot.userId, projectId, artifactId: artifactId ?? null, sessionEpoch: identitySnapshot.epoch });
      }
      setAppliedJob(context.jobId ?? null);
      notify({ id: `generation:${projectId}`, kind: "success", message: "generation.appliedToast" });
    }, "applyFailed");
  }

  async function savePoster(spec: DocumentSpec, sample?: File) {
    if (!document || !artifactId || spec.documentId !== document.documentId || spec.revision !== document.revision) return false;
    return run("apply", async (signal, isCurrent, onCommitted) => {
      const asset = sample ? await clients.image.uploadAsset(projectId, sample, undefined, signal) : null;
      if (!isCurrent()) return;
      signal.throwIfAborted();
      const next = asset ? { ...spec, elements: spec.elements.map(element =>
        element.kind === "image" && element.id === "poster-background" ? { ...element, assetId: asset.assetId, imageVersionId: undefined } : element) } : spec;
      const saved = await clients.document.save(projectId, next, signal);
      if (!isCurrent()) return;
      signal.throwIfAborted();
      onCommitted(document, saved);
      setDocument(saved);
      setTargetId("poster-background");
      notify({ id: `generation:${projectId}`, kind: "success", message: "generation.appliedToast" });
    }, "applyFailed");
  }

  function reloadDocument() {
    return run("apply", async (signal, isCurrent) => {
      const latest = await clients.document.load(projectId, signal);
      if (isCurrent() && !signal.aborted) setDocument(latest);
    }, "loadFailed");
  }

  const retryPolling = useCallback(() => {
    const frozen = currentAttempt.current;
    if (!frozen?.jobId) return;
    setPollError(null);
    workflow.recover({ ...frozen, artifactId: artifactId ?? null });
  }, [workflow, artifactId]);

  return { project, document, sessionReady, sessionOwnerId: verifiedSession.userId, sessionScope: sessionReady ? identity.epoch : null, accountScopeKey, loading, loadError, refresh: () => setReload(value => value + 1),
    promptDirty: Boolean(artifactId && dirty), savingPrompt, draftError, retrySavePrompt: () => setSaveRetry(value => value + 1),
    imageDraft, setImageDraft, prompt, setPrompt, originalPrompt, undoEnhance: () => { if (originalPrompt !== null) setPrompt(originalPrompt); setOriginalPrompt(null); },
    targetId, setTargetId: (id: string) => { pendingFrame.current = null; setTargetId(id); },
    attempt, job, busy, polling, pollError, retryPolling, actionError, billingError, clearBillingError: () => setBillingError(null),
    applied: Boolean(job && (appliedJob === job.jobId || document?.elements.some(element =>
      element.id === job.targetId && element.kind === "image" && !!job.resultAssetId && element.assetId === job.resultAssetId &&
      (!job.versionId || element.imageVersionId === job.versionId)))),
    generate, enhance, apply, savePoster, reloadDocument };
}
