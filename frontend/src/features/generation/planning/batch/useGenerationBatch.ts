import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { sessionIdentity } from "@/features/auth/session-identity";
import type { ImageBilling } from "@/features/image-billing";
import { imageBillingSessionScope, immutableImageBilling, parseImageBilling } from "@/features/image-billing/payload";
import { APIError } from "@/lib/api/client";
import { batchApi, type ApprovedOutline, type BatchAction, type BatchApplyRequest, type BatchCapability, type BatchControlRequest, type GenerationBatch, type GuidedGeneration, type StartRequest } from "./api";

const POLL_MS = 2_000;

type BatchRead = { epoch: number; version: number; batchId: string | null };
type BatchSource = "latest" | "status" | "mutation";

function isNewerBatch(candidate: GenerationBatch, current: GenerationBatch) {
  if (candidate.id === current.id) return false;
  const difference = Date.parse(candidate.createdAt) - Date.parse(current.createdAt);
  if (difference !== 0) return difference > 0;
  // PostgreSQL preserves microseconds, which Date.parse truncates.
  const fraction = (time: string) => (time.match(/\.(\d+)/)?.[1] ?? "").padEnd(9, "0");
  const candidateFraction = fraction(candidate.createdAt);
  const currentFraction = fraction(current.createdAt);
  return candidateFraction === currentFraction ? candidate.id > current.id : candidateFraction > currentFraction;
}

function errorCode(error: unknown) {
  if (!(error instanceof APIError) || error.status === 0 || error.code === "invalid_response") return "unconfirmed";
  return error.status === 401 ? "unauthenticated" : error.code;
}

function rejected(error: unknown) {
  return error instanceof APIError && error.status >= 400 && error.status < 500 &&
    error.status !== 408 && error.status !== 429;
}

function readPending(key: string): StartRequest | null {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) ?? "null") as Partial<StartRequest> | null;
    if (!value || typeof value.idempotencyKey !== "string" || typeof value.approvedOutlineId !== "string" ||
        typeof value.contentHash !== "string" || typeof value.baseWorkspaceVersion !== "number" ||
        !Number.isInteger(value.baseWorkspaceVersion)) return null;
    // Whitelist replay fields. A malformed personal binding is never a platform retry.
    if (value.styleId !== undefined && typeof value.styleId !== "string") return null;
    let guided: GuidedGeneration | undefined;
    if (value.design !== undefined || value.settings !== undefined) {
      if (!value.design || !value.settings || !value.imageBilling || value.styleId !== undefined) return null;
      const { layoutId, variantId, styleId } = value.design;
      const { aspectRatio, resolution, quality } = value.settings;
      if (typeof layoutId !== "string" || !layoutId ||
          (variantId !== undefined && typeof variantId !== "string") ||
          (styleId !== undefined && typeof styleId !== "string")) return null;
      const design = { layoutId, variantId, styleId };
      if (resolution === "auto" && aspectRatio === "2:3" && quality === "auto") {
        guided = { design, settings: { aspectRatio, resolution, quality } };
      } else if (resolution === "1k" && ["1:1","2:3","3:2"].includes(aspectRatio) &&
                 ["low","medium","high"].includes(quality)) {
        guided = { design, settings: { aspectRatio, resolution, quality } };
      } else return null;
    }
    const imageBilling = parseImageBilling(value.imageBilling);
    if (value.imageBilling !== undefined && !imageBilling) return null;
    if (value.providerMode !== undefined && (!guided || imageBilling?.source !== "platform" ||
        (value.providerMode !== "mock" && value.providerMode !== "real"))) return null;
    return {
      ...(value.providerMode && { providerMode: value.providerMode }),
      idempotencyKey: value.idempotencyKey, approvedOutlineId: value.approvedOutlineId,
      contentHash: value.contentHash, baseWorkspaceVersion: value.baseWorkspaceVersion,
      ...guided,
      ...(imageBilling && { imageBilling }),
      ...(value.styleId && { styleId: value.styleId }),
    };
  } catch {
    return null;
  }
}

function writePending(key: string, value: StartRequest | null) {
  try {
    if (value) sessionStorage.setItem(key, JSON.stringify(value));
    else sessionStorage.removeItem(key);
  } catch { /* Without storage a lost response is recovered by reloading the latest batch. */ }
}

export function needsPolling(batch: GenerationBatch | null) {
  return batch !== null && (batch.status === "running" ||
    batch.pages.some(page => page.state === "dispatching" || page.state === "generating" ||
      (page.state === "unknown" && (batch.status === "needs_attention" || batch.status === "paused"))));
}

/**
 * Owns the batch of one artifact. The server is the owner of the page → job →
 * asset mapping: this hook only reads it, so there is no client-side image
 * polling or submit loop next to the image workflow. Mount it with a key that
 * changes with the user and the approved outline; state is never reused.
 */
export function useGenerationBatch({ projectId, artifactId, userId, capability, approvedOutlineId, workspaceVersion, onArtifactsChanged }: {
  projectId: string;
  artifactId: string;
  userId: string;
  capability: BatchCapability;
  approvedOutlineId: string | null;
  workspaceVersion: number;
  onArtifactsChanged?: () => void;
}) {
  const api = useMemo(() => batchApi({ projectId, artifactId }), [projectId, artifactId]);
  const storage = `infocraft:batch-start:${userId}:${projectId}:${artifactId}`;
  const [batch, setBatch] = useState<GenerationBatch | null>(null);
  const [approved, setApproved] = useState<ApprovedOutline | null>(null);
  const [loading, setLoading] = useState(true);
  const [bootstrapError, setBootstrapError] = useState<"request_failed" | "unauthenticated" | null>(null);
  const [bootstrapRetry, setBootstrapRetry] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pendingRequest, setPendingStart] = useState<StartRequest | null>(() => readPending(storage));
  const pendingStart = pendingRequest?.approvedOutlineId === approvedOutlineId ? pendingRequest : null;
  const [pollInterrupted, setPollInterrupted] = useState(false);
  const mounted = useRef(true);
  const running = useRef(false);
  const currentBatch = useRef<GenerationBatch | null>(null);
  const session = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  // Bumped by every committed batch so a slower poll cannot overwrite it.
  const version = useRef(0);
  const controlRequests = useRef(new Map<string, BatchControlRequest>());
  const applyRequests = useRef(new Map<string, BatchApplyRequest>());

  const capture = useCallback((): BatchRead => ({
    epoch: session.epoch, version: version.current, batchId: currentBatch.current?.id ?? null,
  }), [session.epoch]);
  const isCurrent = useCallback(({ epoch }: BatchRead) => {
    const active = sessionIdentity.getSnapshot();
    return mounted.current && active.known && active.epoch === epoch && active.userId === userId;
  }, [userId]);
  const commit = useCallback((value: GenerationBatch | null, read: BatchRead, source: BatchSource) => {
    if (!isCurrent(read)) return false;
    const current = currentBatch.current;
    const newerBatch = value !== null && (current === null || isNewerBatch(value, current));
    if (source === "status" && (value?.id !== read.batchId || current?.id !== read.batchId)) return false;
    if (value && current && value.id !== current.id && !newerBatch) return false;
    if (version.current !== read.version && (source === "status" || !newerBatch)) return false;
    version.current++;
    if (current?.id !== value?.id || source === "status") setPollInterrupted(false);
    currentBatch.current = value;
    setBatch(value);
    return true;
  }, [isCurrent]);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    if (!session.known || session.userId !== userId) return;
    let active = true;
    const read = capture();
    void Promise.allSettled([
      api.latest(),
      approvedOutlineId ? api.approvedOutline(approvedOutlineId) : Promise.resolve(null),
    ]).then(([latest, outlineResult]) => {
      if (!active || !isCurrent(read)) return;
      if ([latest, outlineResult].some(result => result.status === "rejected" && errorCode(result.reason) === "unauthenticated")) {
        setBootstrapError("unauthenticated");
        setLoading(false);
        return;
      }
      const items = latest.status === "fulfilled" ? latest.value?.items : undefined;
      const outline = outlineResult.status === "fulfilled" ? outlineResult.value?.outline : undefined;
      const validOutline = Boolean(outline && outline.id === approvedOutlineId && outline.status === "approved" &&
        Array.isArray(outline.pages) && outline.pages.length > 0);
      if (outline && validOutline) setApproved(outline);
      const current = Array.isArray(items) ? items[0] ?? null : null;
      if (Array.isArray(items) && commit(current, read, "latest")) {
        const reconciled = (request: StartRequest) => request.approvedOutlineId !== approvedOutlineId ||
          request.idempotencyKey === current?.idempotencyKey;
        const saved = readPending(storage);
        if (saved && reconciled(saved)) writePending(storage, null);
        setPendingStart(previous => previous && reconciled(previous) ? null : previous);
      }
      setBootstrapError(Array.isArray(items) && (approvedOutlineId === null || validOutline) ? null : "request_failed");
      setLoading(false);
    });
    return () => { active = false; };
  }, [api, approvedOutlineId, bootstrapRetry, capture, commit, isCurrent, session.known, session.userId, storage, userId]);

  function retryBootstrap() {
    if (loading) return;
    setLoading(true);
    setBootstrapRetry(value => value + 1);
  }

  const sessionReady = session.known && session.userId === userId;
  const polling = sessionReady && bootstrapError !== "unauthenticated" && needsPolling(batch) && !pollInterrupted && !busy;
  useEffect(() => {
    if (!polling || !batch) return;
    let active = true;
    const timer = setTimeout(async () => {
      const read = capture();
      try {
        const response = await api.get(batch.id);
        if (active && !running.current) commit(response.batch, read, "status");
      } catch {
        if (active && !running.current && isCurrent(read) && version.current === read.version) setPollInterrupted(true);
      }
    }, POLL_MS);
    return () => { active = false; clearTimeout(timer); };
  }, [api, batch, capture, commit, isCurrent, polling]);

  async function run(operation: (read: BatchRead) => Promise<void>) {
    const read = capture();
    if (running.current || !isCurrent(read) || bootstrapError === "unauthenticated") return false;
    running.current = true;
    setBusy(true);
    setError(null);
    try {
      await operation(read);
      return isCurrent(read);
    } catch (error) {
      if (isCurrent(read) && currentBatch.current?.id === (read.batchId ?? undefined)) setError(errorCode(error));
      return false;
    } finally {
      running.current = false;
      if (mounted.current) setBusy(false);
    }
  }

  async function readStatus(id: string, read: BatchRead) {
    if (!isCurrent(read) || currentBatch.current?.id !== id) return false;
    const response = await api.get(id);
    return commit(response.batch, read, "status");
  }

  async function acceptMutation(value: GenerationBatch, read: BatchRead, replay = false) {
    if (replay && isCurrent(read) && currentBatch.current?.id === value.id) {
      if (await readStatus(value.id, capture()).catch(() => false)) return true;
      // The replay record can predate a status already displayed by this tab.
      const current = currentBatch.current;
      if (current?.id === value.id && Date.parse(value.updatedAt) < Date.parse(current.updatedAt)) return false;
    }
    if (commit(value, read, "mutation")) return true;
    if (isCurrent(read) && currentBatch.current?.id === value.id) {
      return readStatus(value.id, capture()).catch(() => false);
    }
    return false;
  }

  const canStart = sessionReady && !loading && bootstrapError !== "unauthenticated" &&
    (pendingStart !== null || (capability.enabled && !bootstrapError && approved !== null));

  const start = (billing?: ImageBilling, styleId?: string, guided?: GuidedGeneration) => {
    if (!canStart || (!pendingStart && !billing)) return Promise.resolve(false);
    // A retry repeats the stored request, so a lost response never allocates twice.
    const mode = capability.providerMode;
    if (!pendingStart && guided && billing?.source === "platform" && mode === "unavailable") return Promise.resolve(false);
    const request: StartRequest | null = pendingStart ?? (approved && {
      approvedOutlineId: approved.id, contentHash: approved.contentHash,
      baseWorkspaceVersion: workspaceVersion, idempotencyKey: crypto.randomUUID(),
      ...(styleId && { styleId }),
      ...guided,
      ...(guided && billing?.source === "platform" && mode !== "unavailable" && { providerMode: mode }),
      ...(billing && (guided || billing.source === "user") && { imageBilling: immutableImageBilling(billing) }),
    });
    if (!request) return Promise.resolve(false);
    return run(async read => {
      writePending(storage, request);
      setPendingStart(request);
      let reconciling = !!pendingStart?.design;
      try {
        if (reconciling) {
          // Resolve a lost start response by key before explicitly replaying the same request.
          const latest = (await api.latest()).items[0];
          if (!isCurrent(read)) return;
          if (latest?.idempotencyKey === request.idempotencyKey) {
            writePending(storage, null);
            setPendingStart(null);
            await acceptMutation(latest, read);
            onArtifactsChanged?.();
            return;
          }
        }
        reconciling = false;
        const response = await api.start(request);
        if (!isCurrent(read)) return;
        writePending(storage, null);
        setPendingStart(null);
        await acceptMutation(response.batch, read);
        onArtifactsChanged?.();
      } catch (error) {
        // This specific admission error precedes allocation. Never unlock an uncertain replay on a 5xx.
        const unavailable = !pendingStart && error instanceof APIError &&
          error.status === 503 && error.code === "generation_unavailable";
        if (!reconciling && (rejected(error) || unavailable) && isCurrent(read)) {
          writePending(storage, null);
          setPendingStart(null);
        }
        throw error;
      }
    });
  };

  const refresh = () => run(async read => {
    if (read.batchId) await readStatus(read.batchId, read);
  });

  const control = (action: BatchAction, pageId: string | null = null) => run(async read => {
    if (!batch || read.batchId !== batch.id) return;
    const slot = JSON.stringify([batch.id, action, pageId, pageId ? batch.pages.find(page => page.pageId === pageId)?.attempt : null]);
    const previous = controlRequests.current.get(slot);
    const request = previous ?? { action, pageId, idempotencyKey: crypto.randomUUID() };
    controlRequests.current.set(slot, request);
    try {
      const response = await api.control(batch.id, request);
      const reconciled = await acceptMutation(response.batch, read, previous !== undefined);
      if (reconciled || !isCurrent(read) || currentBatch.current?.id !== batch.id) controlRequests.current.delete(slot);
    } catch (error) {
      if (rejected(error)) controlRequests.current.delete(slot);
      if (isCurrent(read)) await readStatus(batch.id, capture()).catch(() => {});
      throw error;
    }
  });

  const apply = (pageId: string) => run(async read => {
    const page = batch?.pages.find(item => item.pageId === pageId);
    if (!batch || !page || read.batchId !== batch.id) return;
    const slot = `${batch.id}:${pageId}`;
    const previous = applyRequests.current.get(slot);
    try {
      let request = previous;
      if (!request) {
        const output = await api.outputArtifact(page.outputArtifactId).catch(error => {
          throw error instanceof APIError && error.status === 404 ? new APIError(409, "target_unavailable", error.message) : error;
        });
        if (!isCurrent(read) || currentBatch.current?.id !== batch.id) return;
        request = { baseRevision: output.artifact.revision, idempotencyKey: crypto.randomUUID() };
        applyRequests.current.set(slot, request);
      }
      const response = await api.apply(batch.id, pageId, request);
      applyRequests.current.delete(slot);
      await acceptMutation(response.batch, read);
      if (isCurrent(read)) onArtifactsChanged?.();
    } catch (error) {
      if (rejected(error)) applyRequests.current.delete(slot);
      throw error;
    }
  });

  return {
    batch, approved, loading, bootstrapError, retryBootstrap, hasRetried: bootstrapRetry > 0, canStart, busy, error, pendingStart, pollInterrupted,
    accountScope: sessionReady ? imageBillingSessionScope(session) : null,
    start, refresh, control, apply, clearError: () => setError(null),
  };
}
