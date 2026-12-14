import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { APIError } from "@/lib/api/client";
import { batchApi, type ApprovedOutline, type BatchAction, type BatchCapability, type GenerationBatch, type StartRequest } from "./api";

const POLL_MS = 2_000;

function errorCode(error: unknown) {
  if (error instanceof APIError) return error.status === 0 ? "unconfirmed" : error.status === 401 ? "unauthenticated" : error.code;
  return "unconfirmed";
}

// A 4xx answer is definite: the request did not and will not take effect.
function rejected(error: unknown) {
  return error instanceof APIError && error.status >= 400 && error.status < 500 && error.status !== 429;
}

function readPending(key: string): StartRequest | null {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) ?? "null") as Partial<StartRequest> | null;
    return value && typeof value.idempotencyKey === "string" && typeof value.approvedOutlineId === "string" &&
      typeof value.contentHash === "string" && typeof value.baseWorkspaceVersion === "number" ? value as StartRequest : null;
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
    batch.pages.some(page => page.state === "dispatching" || page.state === "generating"));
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
  const [bootstrapError, setBootstrapError] = useState(false);
  const [bootstrapRetry, setBootstrapRetry] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [pendingRequest, setPendingStart] = useState<StartRequest | null>(() => readPending(storage));
  const pendingStart = pendingRequest?.approvedOutlineId === approvedOutlineId ? pendingRequest : null;
  const [pollInterrupted, setPollInterrupted] = useState(false);
  const mounted = useRef(true);
  const running = useRef(false);
  // Bumped by every committed batch so a slower poll cannot overwrite it.
  const version = useRef(0);
  const applyKeys = useRef(new Map<string, string>());

  const commit = useCallback((value: GenerationBatch | null) => {
    version.current++;
    setBatch(value);
  }, []);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    let active = true;
    const seen = version.current;
    void Promise.allSettled([
      api.latest(),
      approvedOutlineId ? api.approvedOutline(approvedOutlineId) : Promise.resolve(null),
    ]).then(([latest, outlineResult]) => {
      if (!active) return;
      const items = latest.status === "fulfilled" ? latest.value?.items : undefined;
      const outline = outlineResult.status === "fulfilled" ? outlineResult.value?.outline : undefined;
      const validOutline = Boolean(outline && outline.id === approvedOutlineId && outline.status === "approved" &&
        Array.isArray(outline.pages) && outline.pages.length > 0);
      if (outline && validOutline) setApproved(outline);
      if (Array.isArray(items) && version.current === seen) {
        const current = items[0] ?? null;
        commit(current);
        const reconciled = (request: StartRequest) => request.approvedOutlineId !== approvedOutlineId ||
          request.idempotencyKey === current?.idempotencyKey;
        const saved = readPending(storage);
        if (saved && reconciled(saved)) writePending(storage, null);
        setPendingStart(previous => previous && reconciled(previous) ? null : previous);
      }
      setBootstrapError(!Array.isArray(items) || (approvedOutlineId !== null && !validOutline));
      setLoading(false);
    });
    return () => { active = false; };
  }, [api, approvedOutlineId, bootstrapRetry, commit, storage]);

  function retryBootstrap() {
    if (loading) return;
    setLoading(true);
    setBootstrapRetry(value => value + 1);
  }

  const polling = needsPolling(batch) && !pollInterrupted;
  useEffect(() => {
    if (!polling || !batch) return;
    const timer = setTimeout(async () => {
      const seen = version.current;
      try {
        const response = await api.get(batch.id);
        if (mounted.current && version.current === seen) commit(response.batch);
      } catch {
        if (mounted.current && version.current === seen) setPollInterrupted(true);
      }
    }, POLL_MS);
    return () => clearTimeout(timer);
  }, [api, batch, commit, polling]);

  // One operation at a time; a second click while one is running does nothing.
  async function run(operation: () => Promise<void>) {
    if (running.current) return false;
    running.current = true;
    setBusy(true);
    setError(null);
    try {
      await operation();
      return true;
    } catch (error) {
      if (mounted.current) setError(errorCode(error));
      return false;
    } finally {
      running.current = false;
      if (mounted.current) setBusy(false);
    }
  }

  const canStart = capability.enabled && !loading && (pendingStart !== null || (!bootstrapError && approved !== null));

  const start = () => {
    if (!canStart) return Promise.resolve(false);
    // A retry repeats the stored request, so a lost response never allocates twice.
    const request = pendingStart ?? {
      approvedOutlineId: approved!.id, contentHash: approved!.contentHash,
      baseWorkspaceVersion: workspaceVersion, idempotencyKey: crypto.randomUUID(),
    };
    return run(async () => {
      writePending(storage, request);
      setPendingStart(request);
      try {
        const response = await api.start(request);
        if (!mounted.current) return;
        writePending(storage, null);
        setPendingStart(null);
        setPollInterrupted(false);
        commit(response.batch);
        onArtifactsChanged?.();
      } catch (error) {
        if (rejected(error) && mounted.current) {
          writePending(storage, null);
          setPendingStart(null);
        }
        throw error;
      }
    });
  };

  const refresh = () => run(async () => {
    if (!batch) return;
    const response = await api.get(batch.id);
    if (!mounted.current) return;
    setPollInterrupted(false);
    commit(response.batch);
  });

  const control = (action: BatchAction, pageId: string | null = null) => run(async () => {
    if (!batch) return;
    try {
      const response = await api.control(batch.id, { action, pageId, idempotencyKey: crypto.randomUUID() });
      if (mounted.current) commit(response.batch);
    } catch (error) {
      // Show the committed state after a control whose outcome is not confirmed.
      const current = await api.get(batch.id).catch(() => null);
      if (mounted.current && current) commit(current.batch);
      throw error;
    }
  });

  const apply = (pageId: string) => run(async () => {
    const page = batch?.pages.find(item => item.pageId === pageId);
    if (!batch || !page) return;
    const slot = `${batch.id}:${pageId}`;
    const idempotencyKey = applyKeys.current.get(slot) ?? crypto.randomUUID();
    applyKeys.current.set(slot, idempotencyKey);
    try {
      const output = await api.outputArtifact(page.outputArtifactId).catch(error => {
        throw error instanceof APIError && error.status === 404 ? new APIError(409, "target_unavailable", error.message) : error;
      });
      const response = await api.apply(batch.id, pageId, { baseRevision: output.artifact.revision, idempotencyKey });
      if (!mounted.current) return;
      applyKeys.current.delete(slot);
      commit(response.batch);
      onArtifactsChanged?.();
    } catch (error) {
      if (rejected(error)) applyKeys.current.delete(slot);
      throw error;
    }
  });

  return {
    batch, approved, loading, bootstrapError, retryBootstrap, canStart, busy, error, pendingStart, pollInterrupted,
    start, refresh, control, apply, clearError: () => setError(null),
  };
}
