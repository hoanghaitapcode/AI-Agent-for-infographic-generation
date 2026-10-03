import { DocumentAPIError, type DocumentAPI } from "./api/documents";
import type { DocumentSpec } from "./types";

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
  private controller: AbortController | null = null;
  private beforeRequest: PersistenceState = this.state;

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
    this.controller = new AbortController();
    this.publish({ ...this.state, phase, error: null, errorStatus: undefined });
    return { id: ++this.requestID, signal: this.controller.signal };
  }

  load = async (discardDraft = false): Promise<boolean> => {
    if (isBusy(this.state) || (this.state.dirty && !discardDraft)) return false;
    const request = this.begin("loading");
    try {
      const spec = await this.api.load(this.projectId, request.signal);
      if (request.id !== this.requestID) return false;
      this.accept(spec);
      return true;
    } catch (error) {
      if (request.id === this.requestID) this.failure(error);
      return false;
    }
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

  private commit = async (submit: (spec: DocumentSpec, signal: AbortSignal) => Promise<DocumentSpec>): Promise<boolean> => {
    const submitted = this.state.draft!;
    const request = this.begin("saving");
    try {
      const spec = await submit(submitted, request.signal);
      if (request.id !== this.requestID) return false;
      if (spec.documentId !== submitted.documentId || spec.revision !== submitted.revision + 1) {
        throw new DocumentAPIError(0, "invalid_response", "Phản hồi lưu không khớp tài liệu hoặc revision. Bản nháp vẫn được giữ.");
      }
      this.accept(spec);
      return true;
    } catch (error) {
      if (request.id === this.requestID) this.failure(error);
      return false;
    }
  };

  // Called when the editor unmounts or switches projects. Ignore late responses,
  // including transports which resolve even after an AbortSignal is cancelled.
  cancelPending = () => {
    ++this.requestID;
    this.controller?.abort();
    if (isBusy(this.state)) this.publish(this.beforeRequest);
  };
}
