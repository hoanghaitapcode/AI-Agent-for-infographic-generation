import { DocumentAPIError, type DocumentAPI } from "./api/documents";
import type { DocumentSpec } from "./types";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { versionAPI } from "@/features/data-versions/api";
import { APIError } from "@/lib/api/client";

export type CommitKind = "save" | "apply" | "restore";

export type CommitNotification = {
  scope: string;
  revision: number;
  kind: CommitKind;
};

export type DocumentRestoreFn = (
  projectId: string,
  sourceRevision: number,
  baseRevision: number,
  signal: AbortSignal
) => Promise<DocumentSpec>;

export interface DocumentRestoreAdapter {
  restore: DocumentRestoreFn;
}

export type RestoreReason =
  | "busy"
  | "confirmation_required"
  | "failed"
  | "stale_scope";

export type RestoreResult =
  | { ok: true; revision: number }
  | { ok: false; reason: RestoreReason };

export type PersistenceState = {
  phase: "idle" | "loading" | "ready" | "saving" | "error" | "conflict";
  pendingKind?: CommitKind | null;
  draft: DocumentSpec | null;
  savedRevision: number | null;
  dirty: boolean;
  error: string | null;
  currentRevision: number | null;
  errorStatus?: number;
};

function canonical(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(canonical).join(",")}]`;
  if (value !== null && typeof value === "object") {
    const entries = Object.entries(value).sort(([a], [b]) => a.localeCompare(b))
      .map(([key, item]) => `${JSON.stringify(key)}:${canonical(item)}`);
    return "{" + entries.join(",") + "}";
  }
  return JSON.stringify(value);
}

function freeze<T>(value: T): T {
  if (value !== null && typeof value === "object") {
    Object.values(value).forEach(freeze);
    Object.freeze(value);
  }
  return value;
}

const isBusy = (state: PersistenceState) => state.phase === "loading" || state.phase === "saving";

// One store owns the document state shared by the canvas and save controls.
// A remote illustration may advance the base revision without saving local edits.
export class DocumentPersistence {
  private state: PersistenceState = {
    phase: "idle", draft: null, savedRevision: null, dirty: false, error: null, currentRevision: null, pendingKind: null,
  };
  private saved: DocumentSpec | null = null;
  private listeners = new Set<() => void>();
  private commitListeners = new Set<(notification: CommitNotification) => void>();
  private requestID = 0;
  private beforeRequest: PersistenceState = this.state;
  private activeRequest: { id: number; cancel: () => void } | null = null;
  private restoreHandler: DocumentRestoreFn;

  constructor(
    private projectId: string,
    private api: DocumentAPI,
    restoreDependency?: DocumentRestoreFn | DocumentRestoreAdapter
  ) {
    if (restoreDependency) {
      this.restoreHandler =
        typeof restoreDependency === "function"
          ? restoreDependency
          : restoreDependency.restore.bind(restoreDependency);
    } else if ("restore" in api && typeof (api as { restore?: unknown }).restore === "function") {
      this.restoreHandler = (api as { restore: DocumentRestoreFn }).restore.bind(api);
    } else {
      this.restoreHandler = versionAPI.restore.bind(versionAPI);
    }
  }

  snapshot = () => this.state;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  };
  subscribeCommit = (listener: (notification: CommitNotification) => void) => {
    this.commitListeners.add(listener);
    return () => { this.commitListeners.delete(listener); };
  };
  private publish(next: PersistenceState) {
    this.state = Object.freeze(next);
    this.listeners.forEach((listener) => listener());
  }
  private accept(spec: DocumentSpec, kind: CommitKind = "save", local?: DocumentSpec) {
    this.saved = freeze(structuredClone(spec));
    this.publish({
      phase: "ready",
      pendingKind: null,
      draft: local ? freeze(local) : this.saved,
      savedRevision: spec.revision,
      dirty: !!local && canonical(local) !== canonical(this.saved),
      error: null,
      currentRevision: null,
      errorStatus: undefined,
    });
    this.commitListeners.forEach((listener) =>
      listener({ scope: this.projectId, revision: spec.revision, kind })
    );
  }
  private failure(error: unknown) {
    const failure = error instanceof APIError ? error : undefined;
    const isConflict = failure?.status === 409;
    const message = error instanceof Error ? error.message : "Mất kết nối hoặc yêu cầu chưa hoàn tất. Bản nháp vẫn được giữ.";
    this.publish({
      ...this.state,
      phase: isConflict ? "conflict" : "error",
      pendingKind: null,
      error: message,
      currentRevision: isConflict ? (failure.currentRevision ?? this.state.savedRevision) : this.state.currentRevision,
      errorStatus: failure?.status,
    });
  }
  private begin(phase: "loading" | "saving", pendingKind: CommitKind | null = null) {
    this.beforeRequest = this.state;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    const id = ++this.requestID;
    const finish = () => {
      clearTimeout(timer);
      if (this.activeRequest?.id === id) this.activeRequest = null;
    };
    this.activeRequest = { id, cancel: () => { controller.abort("scope_changed"); finish(); } };
    this.publish({ ...this.state, phase, pendingKind, error: null, errorStatus: undefined });
    return { id, signal: controller.signal, finish };
  }

  load = async (discardDraft = false): Promise<boolean> => {
    if (isBusy(this.state) || (this.state.dirty && !discardDraft)) return false;
    const request = this.begin("loading");
    try {
      const spec = await this.api.load(this.projectId, request.signal);
      if (request.id !== this.requestID) return false;
      request.signal.throwIfAborted();
      this.accept(spec);
      return true;
    } catch (error) {
      if (request.id === this.requestID) this.failure(error);
      return false;
    } finally { request.finish(); }
  };

  async syncIllustration(assetId: string, baseRevision: number, signal: AbortSignal) {
    const base = this.saved;
    if (!base || isBusy(this.state)) return "busy";
    const remote = await this.api.load(this.projectId, signal);
    signal.throwIfAborted();
    const { draft } = this.state;
    if (!draft || this.saved !== base || isBusy(this.state)) return "busy";
    // An earlier save prevented the worker from attaching the asset. Offer
    // the history result explicitly, never replace a user-selected image.
    if (base.revision > baseRevision && canonical(remote) === canonical(base)) return "history";
    const expected = withIllustration(base, assetId);
    if (base.revision !== baseRevision || !expected ||
        canonical(remote) !== canonical({ ...expected, revision: baseRevision + 1 })) return "changed";
    const merged = withIllustration(draft, assetId);
    if (!merged) return "changed";
    this.accept(remote, "apply", { ...merged, revision: remote.revision });
    return "attached";
  }

  updateDraft = (next: DocumentSpec): boolean => {
    if (isBusy(this.state) || !this.saved) return false;
    const draft = freeze(structuredClone({ ...next, documentId: this.saved.documentId, revision: this.saved.revision }));
    this.publish({ ...this.state, draft, dirty: canonical(draft) !== canonical(this.saved) });
    return true;
  };

  save = async (): Promise<boolean> => {
    if (isBusy(this.state) || !this.state.dirty || !this.state.draft || this.state.currentRevision !== null) return false;
    return this.commit((spec, signal) => this.api.save(this.projectId, spec, signal), "save");
  };

  // Scoped Apply starts from a clean saved revision; its server response becomes
  // the one shared document state only after identity/revision verification.
  applyOperation = async (submit: (spec: DocumentSpec, signal: AbortSignal) => Promise<DocumentSpec>): Promise<boolean> => {
    if (isBusy(this.state) || this.state.dirty || !this.state.draft || this.state.currentRevision !== null) return false;
    return this.commit(submit, "apply");
  };

  // Commit a scoped local transformation without publishing it as an unsaved
  // draft. Failed image Apply must leave the previous document intact.
  applyUpdate = async (next: DocumentSpec, signal?: AbortSignal): Promise<boolean> => {
    if (signal?.aborted || isBusy(this.state) || this.state.dirty || !this.state.draft || this.state.currentRevision !== null) return false;
    const expected = this.requestID + 1;
    const cancel = () => { if (this.requestID === expected) this.cancelPending(); };
    signal?.addEventListener("abort", cancel, { once: true });
    try {
      return await this.commit((spec, ownedSignal) => this.api.save(this.projectId,
        { ...next, documentId: spec.documentId, revision: spec.revision },
        signal ? AbortSignal.any([signal, ownedSignal]) : ownedSignal));
    } finally { signal?.removeEventListener("abort", cancel); }
  };

  restore = async (
    sourceRevision: number,
    options?: { discardDraft?: boolean }
  ): Promise<RestoreResult> => {
    if (!Number.isInteger(sourceRevision) || sourceRevision < 1) {
      return { ok: false, reason: "failed" };
    }
    if (isBusy(this.state)) {
      return { ok: false, reason: "busy" };
    }
    if (!this.saved || !this.state.draft || this.state.currentRevision !== null) {
      return { ok: false, reason: "failed" };
    }
    if (this.state.dirty && !options?.discardDraft) {
      return { ok: false, reason: "confirmation_required" };
    }

    const baseRevision = this.state.savedRevision!;
    const submittedDocId = this.saved.documentId;
    const request = this.begin("saving", "restore");

    try {
      const spec = await this.restoreHandler(
        this.projectId,
        sourceRevision,
        baseRevision,
        request.signal
      );

      if (request.id !== this.requestID) {
        return { ok: false, reason: "stale_scope" };
      }
      request.signal.throwIfAborted();

      if (spec.documentId !== submittedDocId || spec.revision !== baseRevision + 1) {
        throw new DocumentAPIError(
          0,
          "invalid_response",
          "Phản hồi khôi phục không khớp tài liệu hoặc revision. Bản nháp vẫn được giữ."
        );
      }

      this.accept(spec, "restore");
      return { ok: true, revision: spec.revision };
    } catch (error) {
      if (request.id === this.requestID) {
        this.failure(error);
        return { ok: false, reason: "failed" };
      }
      return { ok: false, reason: "stale_scope" };
    } finally {
      request.finish();
    }
  };

  private commit = async (
    submit: (spec: DocumentSpec, signal: AbortSignal) => Promise<DocumentSpec>,
    kind: CommitKind = "save"
  ): Promise<boolean> => {
    const submitted = this.state.draft!;
    const request = this.begin("saving", kind);
    try {
      const spec = await submit(submitted, request.signal);
      if (request.id !== this.requestID) return false;
      request.signal.throwIfAborted();
      if (spec.documentId !== submitted.documentId || spec.revision !== submitted.revision + 1) {
        throw new DocumentAPIError(0, "invalid_response", "Phản hồi lưu không khớp tài liệu hoặc revision. Bản nháp vẫn được giữ.");
      }
      this.accept(spec, kind);
      return true;
    } catch (error) {
      if (request.id === this.requestID) this.failure(error);
      return false;
    } finally { request.finish(); }
  };

  // Detach the owner, abort transport and release its deadline. The request ID
  // also fences transports that ignore cancellation.
  cancelPending = () => {
    ++this.requestID;
    this.activeRequest?.cancel();
    if (isBusy(this.state)) this.publish(this.beforeRequest);
  };
}

export function withIllustration(spec: DocumentSpec, assetId: string): DocumentSpec | null {
  const target = spec.elements.find(layer => layer.id === "mcp-illustration");
  if (target?.kind !== "image" || target.assetId !== null || target.locks.content) return null;
  return { ...spec, elements: spec.elements.map(layer => layer === target ? { ...target, assetId } : layer) };
}
