import { DocumentAPIError, type DocumentAPI } from "./api/documents";
import type { DocumentSpec } from "./types";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";

export type PersistenceState = {
  phase: "idle" | "loading" | "ready" | "saving" | "error" | "conflict";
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
// No focus refetch, polling, autosave, or automatic conflict retries.
export class DocumentPersistence {
  private state: PersistenceState = {
    phase: "idle", draft: null, savedRevision: null, dirty: false, error: null, currentRevision: null,
  };
  private saved: DocumentSpec | null = null;
  private listeners = new Set<() => void>();
  private requestID = 0;
  private beforeRequest: PersistenceState = this.state;
  private activeRequest: { id: number; cancel: () => void } | null = null;

  constructor(private projectId: string, private api: DocumentAPI) {}

  snapshot = () => this.state;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  };
  private publish(next: PersistenceState) {
    this.state = Object.freeze(next);
    this.listeners.forEach((listener) => listener());
  }
  private accept(spec: DocumentSpec) {
    this.saved = freeze(structuredClone(spec));
    this.publish({ phase: "ready", draft: this.saved, savedRevision: spec.revision, dirty: false, error: null, currentRevision: null });
  }
  private failure(error: unknown) {
    const conflict = error instanceof DocumentAPIError && error.status === 409;
    this.publish({
      ...this.state,
      phase: conflict ? "conflict" : "error",
      error: error instanceof DocumentAPIError ? error.message : "Mất kết nối hoặc yêu cầu chưa hoàn tất. Bản nháp vẫn được giữ.",
      currentRevision: conflict ? (error.currentRevision ?? this.state.savedRevision) : this.state.currentRevision,
      errorStatus: error instanceof DocumentAPIError ? error.status : undefined,
    });
  }
  private begin(phase: "loading" | "saving") {
    this.beforeRequest = this.state;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    const id = ++this.requestID;
    const finish = () => {
      clearTimeout(timer);
      if (this.activeRequest?.id === id) this.activeRequest = null;
    };
    this.activeRequest = { id, cancel: () => { controller.abort("scope_changed"); finish(); } };
    this.publish({ ...this.state, phase, error: null, errorStatus: undefined });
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

  updateDraft = (next: DocumentSpec): boolean => {
    if (isBusy(this.state) || !this.saved) return false;
    const draft = freeze(structuredClone({ ...next, documentId: this.saved.documentId, revision: this.saved.revision }));
    this.publish({ ...this.state, draft, dirty: canonical(draft) !== canonical(this.saved) });
    return true;
  };

  save = async (): Promise<boolean> => {
    if (isBusy(this.state) || !this.state.dirty || !this.state.draft || this.state.currentRevision !== null) return false;
    return this.commit((spec, signal) => this.api.save(this.projectId, spec, signal));
  };

  // Scoped Apply starts from a clean saved revision; its server response becomes
  // the one shared document state only after identity/revision verification.
  applyOperation = async (submit: (spec: DocumentSpec, signal: AbortSignal) => Promise<DocumentSpec>): Promise<boolean> => {
    if (isBusy(this.state) || this.state.dirty || !this.state.draft || this.state.currentRevision !== null) return false;
    return this.commit(submit);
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

  private commit = async (submit: (spec: DocumentSpec, signal: AbortSignal) => Promise<DocumentSpec>): Promise<boolean> => {
    const submitted = this.state.draft!;
    const request = this.begin("saving");
    try {
      const spec = await submit(submitted, request.signal);
      if (request.id !== this.requestID) return false;
      request.signal.throwIfAborted();
      if (spec.documentId !== submitted.documentId || spec.revision !== submitted.revision + 1) {
        throw new DocumentAPIError(0, "invalid_response", "Phản hồi lưu không khớp tài liệu hoặc revision. Bản nháp vẫn được giữ.");
      }
      this.accept(spec);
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
