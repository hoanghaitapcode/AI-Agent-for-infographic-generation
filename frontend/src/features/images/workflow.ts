"use client";

import { promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import type { LayoutSelection, GenerateOptions, GenerateJobRequest, JobResponse, JobStatusResponse } from "@/features/images/api";
import { immutableImageBilling } from "@/features/image-billing/payload";

export type ImageWorkflowClock = {
  now: () => number;
  setTimeout: (handler: () => void, ms: number) => ReturnType<typeof setTimeout>;
  clearTimeout: (handle: ReturnType<typeof setTimeout>) => void;
};

export type ImageWorkflowDeadlines = {
  /** Enqueue / enhance / apply logical deadline. */
  enqueueMs: number;
  /** Single job status read deadline. */
  pollMs: number;
  /** Overall polling budget. */
  budgetMs: number;
  /** Delay between settled polls. */
  intervalMs: number;
};

export const defaultDeadlines: ImageWorkflowDeadlines = {
  enqueueMs: 15000,
  pollMs: 10000,
  budgetMs: 300000,
  intervalMs: 1500,
};

export type ImageWorkflowScope = {
  projectId: string;
  artifactId?: string | null;
  targetId: string;
  baseRevision: number;
  sessionEpoch: number;
};

export type FrozenAttempt = GenerateJobRequest & {
  projectId: string;
  jobId?: string;
  providerJobId?: string;
  artifactId?: string | null;
};

export type ImageWorkflowPhase =
  | "idle"
  | "submitting"
  | "polling"
  | "ready"
  | "failed"
  | "applying"
  | "applied";

export type ImageWorkflowErrorCode =
  | "timeout"
  | "cancelled"
  | "network"
  | "http"
  | "invalid_response"
  | "poll_timed_out"
  | "scope_changed"
  | string;

export type ImageWorkflowState = {
  phase: ImageWorkflowPhase;
  attempt: FrozenAttempt | null;
  job: JobStatusResponse | null;
  error: { kind: "submit" | "poll" | "apply" | "enhance"; code: ImageWorkflowErrorCode; status?: number } | null;
  appliedJobId: string | null;
  appliedAssetId: string | null;
  sessionEpoch: number | null;
};

export type ApplyOutcome =
  | { success: true; assetId: string }
  | { success: false; reason: "revision_changed" | "element_missing" | "invalid_kind" | "content_locked" | "update_failed"; message?: string; status?: number };

export type ImageWorkflowCommitAdapter = {
  /** Apply a finished asset onto the target context (document store or document API). */
  apply: (args: { assetId: string; jobId: string; targetId: string; signal: AbortSignal }) => Promise<ApplyOutcome>;
};

export type ImageWorkflowApi = {
  generateImage: (projectId: string, req: GenerateJobRequest, signal?: AbortSignal) => Promise<JobResponse>;
  getJobStatus: (jobId: string, signal?: AbortSignal) => Promise<JobStatusResponse>;
  enhancePrompt?: (projectId: string, prompt: string, signal?: AbortSignal) => Promise<{ enhancedPrompt: string }>;
};

export type ImageWorkflowDeps = {
  api: ImageWorkflowApi;
  commit: ImageWorkflowCommitAdapter;
  clock?: ImageWorkflowClock;
  deadlines?: Partial<ImageWorkflowDeadlines>;
};

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const STATUSES = ["queued", "running", "succeeded", "failed", "cancelled"] as const;
const isTerminal = (status: string) => status === "succeeded" || status === "failed" || status === "cancelled";
const DEFINITIVE_STATUSES = [400, 403, 404, 409, 422];

export function isDefinitiveImageSubmitError(status: number | undefined, code: string | undefined): boolean {
  // The API uses this exact code only when no reservation has been made.
  return status !== undefined && (DEFINITIVE_STATUSES.includes(status) ||
    (status === 503 && code === "provider_unavailable"));
}

const systemClock: ImageWorkflowClock = {
  now: () => Date.now(),
  setTimeout: (handler, ms) => setTimeout(handler, ms),
  clearTimeout: (handle) => clearTimeout(handle),
};

function statusOf(error: unknown): number | undefined {
  return typeof error === "object" && error !== null && "status" in error && typeof (error as { status?: unknown }).status === "number"
    ? (error as { status: number }).status
    : undefined;
}

function codeOf(error: unknown): string | undefined {
  return typeof error === "object" && error !== null && "code" in error && typeof (error as { code?: unknown }).code === "string"
    ? (error as { code: string }).code
    : undefined;
}

function kindOf(error: unknown): string | undefined {
  return typeof error === "object" && error !== null && "kind" in error && typeof (error as { kind?: unknown }).kind === "string"
    ? (error as { kind: string }).kind
    : undefined;
}

/**
 * Shared image generation sequencing for studio and editor (R13).
 * Owns frozen attempts, poll budget, scope fencing, and apply commit.
 * Does not own React state or DocumentPersistence — callers inject commit adapter.
 */
export class ImageGenerationWorkflow {
  private state: ImageWorkflowState = {
    phase: "idle",
    attempt: null,
    job: null,
    error: null,
    appliedJobId: null,
    appliedAssetId: null,
    sessionEpoch: null,
  };
  private listeners = new Set<(state: ImageWorkflowState) => void>();
  private api: ImageWorkflowApi;
  private commit: ImageWorkflowCommitAdapter;
  private readonly clock: ImageWorkflowClock;
  private readonly deadlines: ImageWorkflowDeadlines;
  private scope: ImageWorkflowScope | null = null;
  private operation: AbortController | null = null;
  private pollTimer: ReturnType<typeof setTimeout> | null = null;
  private pollBudgetTimer: ReturnType<typeof setTimeout> | null = null;
  private pollController: AbortController | null = null;
  private pollBudgetExpired = false;
  private disposed = false;
  private epoch = 0;

  constructor(deps: ImageWorkflowDeps) {
    this.api = deps.api;
    this.commit = deps.commit;
    this.clock = deps.clock ?? systemClock;
    this.deadlines = { ...defaultDeadlines, ...deps.deadlines };
  }

  /** Swap transport/commit collaborators after construction (React effect). */
  configure(deps: Partial<Pick<ImageWorkflowDeps, "api" | "commit">>) {
    if (deps.api) this.api = deps.api;
    if (deps.commit) this.commit = deps.commit;
  }

  getState(): ImageWorkflowState {
    return this.state;
  }

  subscribe(listener: (state: ImageWorkflowState) => void): () => void {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  }

  private emit(next: Partial<ImageWorkflowState>) {
    this.state = { ...this.state, ...next };
    for (const listener of [...this.listeners]) listener(this.state);
  }

  private clearPollTimers(options: { keepBudgetFlag?: boolean } = {}) {
    if (this.pollTimer) { this.clock.clearTimeout(this.pollTimer); this.pollTimer = null; }
    if (this.pollBudgetTimer) { this.clock.clearTimeout(this.pollBudgetTimer); this.pollBudgetTimer = null; }
    this.pollController?.abort("scope_changed");
    this.pollController = null;
    if (!options.keepBudgetFlag) this.pollBudgetExpired = false;
  }

  private isCurrent(token: number, scope: ImageWorkflowScope) {
    return !this.disposed && token === this.epoch &&
      this.scope?.projectId === scope.projectId &&
      this.scope?.sessionEpoch === scope.sessionEpoch &&
      this.scope?.targetId === scope.targetId &&
      (this.scope?.artifactId ?? null) === (scope.artifactId ?? null);
  }

  /** Bind or re-bind the active generation scope (project/target/session). */
  setScope(scope: ImageWorkflowScope | null) {
    const previous = this.scope;
    const identity = (value: ImageWorkflowScope | null) =>
      value ? `${value.projectId}|${value.artifactId ?? ""}|${value.targetId}|${value.sessionEpoch}` : "";
    if (identity(previous) === identity(scope)) {
      this.scope = scope ?? previous;
      return;
    }
    this.scope = scope;
    if (!scope) {
      this.disposeOperation();
      this.clearPollTimers();
      if (this.state.phase !== "idle" || this.state.attempt || this.state.job || this.state.error) {
        this.emit({ phase: "idle", attempt: null, job: null, error: null, appliedJobId: null, appliedAssetId: null, sessionEpoch: null });
      }
      return;
    }
    this.disposeOperation();
    this.clearPollTimers();
    this.emit({
      phase: "idle", attempt: null, job: null, error: null, appliedJobId: null, appliedAssetId: null,
      sessionEpoch: scope.sessionEpoch,
    });
  }

  /** End session/scope: abort in-flight work so late results cannot apply. */
  invalidateSession(sessionEpoch: number) {
    if (this.scope) this.scope = { ...this.scope, sessionEpoch };
    this.disposeOperation();
    this.clearPollTimers();
    this.emit({
      phase: "idle", attempt: null, job: null,
      error: { kind: "submit", code: "sessionExpired" },
      appliedJobId: null, appliedAssetId: null, sessionEpoch,
    });
  }

  private disposeOperation() {
    this.operation?.abort("scope_changed");
    this.operation = null;
    this.epoch += 1;
  }

  private rememberAttempt(attempt: FrozenAttempt, changes: Partial<ImageWorkflowState> = {}) {
    this.emit({ ...changes, attempt: Object.freeze({ ...attempt, imageBilling: immutableImageBilling(attempt.imageBilling) }) });
  }

  clearAttempt() {
    this.emit({ attempt: null, job: null, error: null, appliedJobId: null, appliedAssetId: null, phase: "idle" });
  }

  /**
   * Restore a persisted attempt without submitting or polling
   * (sessionStorage / jobs/latest load). Job-bearing attempts start tracking.
   */
  seed(attempt: FrozenAttempt): void {
    if (this.disposed) return;
    // Never publish the new attempt alongside the previous job's terminal state.
    this.rememberAttempt(attempt, { error: null, job: null, phase: attempt.jobId ? "polling" : "idle" });
  }

  private validateJobResponse(
    response: JobResponse | JobStatusResponse,
    request: FrozenAttempt,
    scope: ImageWorkflowScope,
  ): asserts response is JobResponse | JobStatusResponse {
    if (!uuid.test(response.jobId) || response.projectId !== request.projectId ||
        response.targetId !== request.targetId || response.baseRevision !== request.baseRevision ||
        !STATUSES.includes(response.status) ||
        (response.artifactId !== undefined && (request.artifactId ?? scope.artifactId ?? null) && response.artifactId !== (request.artifactId ?? scope.artifactId)) ||
        (response.idempotencyKey !== undefined && response.idempotencyKey !== request.idempotencyKey)) {
      throw Object.assign(new Error("Unexpected job response"), { code: "invalid_response", status: 0 });
    }
  }

  /**
   * Submit a generation job (or retry an uncertain frozen attempt).
   * Definitive HTTP rejections clear the attempt; uncertain failures keep it.
   */
  async start(input: LayoutSelection & GenerateOptions & { prompt: string; targetId?: string }): Promise<void> {
    if (this.disposed || !this.scope || this.operation) return;
    // A tracked job that has not settled owns the request slot: a fresh submit
    // must never shadow it, or one click sequence could mint a second key and
    // the server would create two images.
    if (this.state.attempt?.jobId && !(this.state.job && isTerminal(this.state.job.status))) return;
    const scope = this.scope;

    const token = ++this.epoch;
    const controller = new AbortController();
    this.operation = controller;
    this.emit({ phase: "submitting", error: null, sessionEpoch: scope.sessionEpoch });

    const frozenUncertain = this.state.attempt && !this.state.attempt.jobId ? this.state.attempt : null;
    const prompt = input.prompt.trim();
    if (!frozenUncertain && (!prompt || promptLength(prompt) > PROMPT_MAX_LENGTH)) {
      this.operation = null;
      this.emit({ phase: "idle" });
      return;
    }

    let request: FrozenAttempt = frozenUncertain
      // Uncertain attempt stays fully frozen (prompt, target, key) — never
      // rebind prompt from current UI input.
      ? frozenUncertain
      : {
          projectId: scope.projectId,
          targetId: input.targetId ?? scope.targetId,
          baseRevision: scope.baseRevision,
          prompt,
          styleId: input.styleId, layoutId: input.layoutId,
          variantId: input.variantId,
          idempotencyKey: crypto.randomUUID(),
          artifactId: scope.artifactId ?? null,
          size: input.size,
          quality: input.quality,
          locale: input.locale,
          analysisId: input.analysisId,
          quoteToken: input.quoteToken,
          contentMode: input.contentMode, contentVersion: input.contentVersion,
          imageBilling: immutableImageBilling(input.imageBilling),
        };

    if (!request.targetId) {
      this.operation = null;
      this.emit({ phase: "idle", error: { kind: "submit", code: "target_changed" } });
      return;
    }

    this.rememberAttempt(request);
    try {
      let response: JobResponse;
      try {
        response = await this.withDeadline(this.deadlines.enqueueMs, signal =>
          this.api.generateImage(request.projectId, {
            targetId: request.targetId,
            baseRevision: request.baseRevision,
            prompt: request.prompt,
            styleId: request.styleId, layoutId: request.layoutId, variantId: request.variantId,
            idempotencyKey: request.idempotencyKey,
            size: request.size,
            quality: request.quality,
            locale: request.locale,
            analysisId: request.analysisId,
            ...(request.quoteToken && { quoteToken: request.quoteToken }),
            contentMode: request.contentMode, contentVersion: request.contentVersion,
            ...(request.imageBilling ? { imageBilling: request.imageBilling } : {}),
          }, AbortSignal.any([controller.signal, signal])), controller.signal);
      } catch (error) {
        const status = statusOf(error);
        if (this.isCurrent(token, scope) && !controller.signal.aborted && isDefinitiveImageSubmitError(status, codeOf(error))) {
          this.emit({ attempt: null, phase: "idle", error: { kind: "submit", code: codeOf(error) ?? "submit_failed", status } });
          return;
        }
        if (this.isCurrent(token, scope)) {
          // Uncertain failure: keep frozen payload/key for explicit recover().
          this.emit({
            phase: "idle",
            error: {
              kind: "submit",
              code: kindOf(error) === "timeout" || codeOf(error) === "timeout" ? "timeout" : kindOf(error) ?? codeOf(error) ?? "submit_failed",
              status,
            },
          });
        }
        return;
      }

      if (!this.isCurrent(token, scope) || controller.signal.aborted) return;
      try {
        this.validateJobResponse(response, request, scope);
      } catch (error) {
        this.emit({ phase: "idle", error: { kind: "submit", code: codeOf(error) ?? "invalid_response", status: statusOf(error) } });
        return;
      }
      if (response.status === "succeeded" || response.status === "failed" || response.status === "cancelled") {
        const job = response as JobStatusResponse;
        this.emit({
          attempt: Object.freeze({ ...request, jobId: response.jobId, providerJobId: response.providerJobId }),
          job: { ...job, createdAt: (job as JobStatusResponse).createdAt ?? "", updatedAt: (job as JobStatusResponse).updatedAt ?? "" } as JobStatusResponse,
          phase: isTerminal(response.status) && response.status !== "succeeded" ? "failed" : response.status === "succeeded" ? "ready" : "polling",
          error: null,
        });
        return;
      }

      request = { ...request, jobId: response.jobId, providerJobId: response.providerJobId };
      this.rememberAttempt(request);
      this.emit({ job: null, phase: "polling", error: null });
      void this.pollLoop(token, scope, request);
    } finally {
      if (this.operation === controller) this.operation = null;
    }
  }

  /**
   * Recover an uncertain attempt:
   * - with jobId: GET-only resume of the known job
   * - without jobId: re-submit the exact frozen payload/key (no silent new key)
   * Optional `sessionEpoch` binds/fences scope when called before setScope (studio load).
   */
  recover(attempt: FrozenAttempt, sessionEpoch?: number): void {
    if (this.disposed || this.operation) return;
    const epoch = sessionEpoch ?? this.scope?.sessionEpoch;
    if (epoch === undefined) return;
    if (!this.scope || this.scope.projectId !== attempt.projectId ||
        this.scope.targetId !== attempt.targetId ||
        (this.scope.artifactId ?? null) !== (attempt.artifactId ?? null)) {
      this.setScope({
        projectId: attempt.projectId,
        artifactId: attempt.artifactId ?? null,
        targetId: attempt.targetId,
        baseRevision: attempt.baseRevision,
        sessionEpoch: epoch,
      });
    } else if (this.scope && sessionEpoch !== undefined && this.scope.sessionEpoch !== sessionEpoch) {
      this.setScope({ ...this.scope, sessionEpoch, baseRevision: attempt.baseRevision });
    }
    if (!this.scope || this.scope.projectId !== attempt.projectId) return;
    this.rememberAttempt(attempt);
    this.emit({ error: null, job: null, phase: attempt.jobId ? "polling" : "submitting" });
    if (attempt.jobId) {
      void this.pollLoop(++this.epoch, this.scope, attempt);
    } else {
      void this.start({ prompt: attempt.prompt, targetId: attempt.targetId });
    }
  }

  /** Manual GET-only recovery for a known job id. Never starts a new job. */
  async check(): Promise<void> {
    const attempt = this.state.attempt;
    if (!attempt?.jobId || !this.scope || this.disposed) return;
    this.clearPollTimers();
    this.emit({ phase: "polling", error: null });
    await this.pollOnce(++this.epoch, this.scope, attempt);
  }

  /** Stop local polling only; job may continue server-side. */
  stopTracking(): void {
    this.clearPollTimers();
    if (this.state.phase === "polling") this.emit({ phase: this.state.job?.status === "succeeded" ? "ready" : "idle" });
  }

  private async withDeadline<T>(timeoutMs: number, work: (signal: AbortSignal) => Promise<T>, parent?: AbortSignal): Promise<T> {
    if (parent?.aborted) {
      throw Object.assign(new Error("Image request stopped"), { kind: "cancelled", code: String(parent.reason ?? "cancelled") });
    }
    const controller = new AbortController();
    let timedOut = false;
    const timer = this.clock.setTimeout(() => { timedOut = true; controller.abort("timeout"); }, timeoutMs);
    let rejectAbort: () => void = () => {};
    const aborted = new Promise<never>((_, reject) => {
      rejectAbort = () => {
        this.clock.clearTimeout(timer);
        reject(Object.assign(new Error("Image request stopped"), { kind: "cancelled", code: String(controller.signal.reason ?? "cancelled") }));
      };
      controller.signal.addEventListener("abort", rejectAbort, { once: true });
    });
    const detach = () => controller.abort(parent?.reason ?? "scope_changed");
    parent?.addEventListener("abort", detach, { once: true });
    if (parent?.aborted) detach();
    try {
      controller.signal.throwIfAborted();
      return await Promise.race([work(controller.signal), aborted]);
    } catch (error) {
      if (timedOut) throw Object.assign(new Error("Request deadline exceeded."), { kind: "timeout", code: "timeout", cause: error });
      if (parent?.aborted) throw Object.assign(new Error("Request cancelled."), { kind: "cancelled", code: String(parent.reason ?? "cancelled") });
      throw error;
    } finally {
      this.clock.clearTimeout(timer);
      parent?.removeEventListener("abort", detach);
      controller.signal.removeEventListener("abort", rejectAbort);
    }
  }

  private async pollOnce(token: number, scope: ImageWorkflowScope, attempt: FrozenAttempt): Promise<void> {
    const request = this.state.attempt ?? attempt;
    if (!request.jobId) return;
    try {
      const next = await this.withDeadline(this.deadlines.pollMs, signal =>
        this.api.getJobStatus(request.jobId!, signal), this.pollController?.signal);
      if (!this.isCurrent(token, scope) || this.disposed) return;
      this.validateJobResponse(next, request, scope);
      if (next.status === "succeeded" && (!next.resultAssetId || !uuid.test(next.resultAssetId))) {
        throw Object.assign(new Error("Unexpected job response"), { code: "invalid_response", status: 0 });
      }
      this.emit({ job: next, error: null, phase: isTerminal(next.status) ? (next.status === "succeeded" ? "ready" : "failed") : "polling" });
      if (isTerminal(next.status)) {
        this.clearPollTimers();
      }
    } catch (error) {
      if (!this.isCurrent(token, scope) || this.disposed) return;
      if (this.pollBudgetExpired || this.pollController?.signal.reason === "budget") {
        this.clearPollTimers();
        this.emit({ phase: "idle", error: { kind: "poll", code: "poll_timed_out" } });
        return;
      }
      this.clearPollTimers();
      const code = codeOf(error) ?? kindOf(error) ?? "pollFailed";
      this.emit({
        phase: "idle",
        error: { kind: "poll", code: code === "timeout" ? "timeout" : code, status: statusOf(error) },
      });
    }
  }

  private async pollLoop(token: number, scope: ImageWorkflowScope, attempt: FrozenAttempt): Promise<void> {
    this.clearPollTimers();
    if (!attempt.jobId || this.disposed) return;
    const controller = new AbortController();
    this.pollController = controller;
    const startedAt = this.clock.now();

    const budget = this.clock.setTimeout(() => {
      if (!this.isCurrent(token, scope)) return;
      this.pollBudgetExpired = true;
      this.pollController?.abort("budget");
      this.clearPollTimers({ keepBudgetFlag: true });
      this.emit({ phase: "idle", error: { kind: "poll", code: "poll_timed_out" } });
    }, this.deadlines.budgetMs);
    this.pollBudgetTimer = budget;

    const tick = async () => {
      await this.pollOnce(token, scope, attempt);
      if (!this.isCurrent(token, scope) || this.disposed) return;
      if (isTerminal(this.state.job?.status ?? "")) {
        if (this.state.job?.status === "succeeded") {
          this.emit({
            phase: "ready",
            error: this.state.job.errorCode === "provider_outcome_unknown" || this.state.job.errorCode === "outcome_unknown"
              ? { kind: "poll", code: "provider_outcome_unknown" }
              : null,
          });
        }
        this.clearPollTimers();
        return;
      }
      if (this.state.error) return;
      if (this.clock.now() - startedAt > this.deadlines.budgetMs) {
        this.clearPollTimers();
        this.emit({ phase: "idle", error: { kind: "poll", code: "poll_timed_out" } });
        return;
      }
      this.pollTimer = this.clock.setTimeout(() => { void tick(); }, this.deadlines.intervalMs);
    };

    void tick();
  }

  /** Commit a succeeded job (or uploaded asset) onto the target document context. */
  async apply(args: { assetId?: string; jobId?: string; targetId?: string } = {}): Promise<ApplyOutcome | null> {
    if (this.disposed || !this.scope || this.operation) return null;
    const scope = this.scope;
    const job = this.state.job;
    const attempt = this.state.attempt;
    const assetId = args.assetId ?? job?.resultAssetId;
    const jobId = args.jobId ?? attempt?.jobId ?? job?.jobId;
    const targetId = args.targetId ?? attempt?.targetId ?? scope.targetId;
    if (!assetId || !jobId || !targetId) return null;
    if (job && args.assetId === undefined && job.status !== "succeeded") return null;

    const token = ++this.epoch;
    const controller = new AbortController();
    this.operation = controller;
    this.emit({ phase: "applying", error: null });
    try {
      const outcome = await this.withDeadline(this.deadlines.enqueueMs, signal =>
        this.commit.apply({ assetId, jobId, targetId, signal: AbortSignal.any([controller.signal, signal] as AbortSignal[]) }), controller.signal);
      if (!this.isCurrent(token, scope) || controller.signal.aborted) return null;
      if (outcome.success) {
        this.emit({ phase: "applied", appliedJobId: jobId, appliedAssetId: assetId, error: null });
      } else {
        this.emit({
          phase: "failed",
          error: {
            kind: "apply",
            code: outcome.reason,
            status: outcome.status ?? (outcome.reason === "revision_changed" ? 409 : undefined),
          },
        });
      }
      return outcome;
    } catch (error) {
      if (!this.isCurrent(token, scope)) return null;
      this.emit({
        phase: "failed",
        error: { kind: "apply", code: kindOf(error) === "timeout" ? "timeout" : codeOf(error) ?? kindOf(error) ?? "update_failed", status: statusOf(error) },
      });
      return { success: false, reason: "update_failed", status: statusOf(error) };
    } finally {
      if (this.operation === controller) this.operation = null;
    }
  }

  async enhance(projectId: string, prompt: string): Promise<{ enhancedPrompt: string } | null> {
    if (!this.api.enhancePrompt || this.disposed || this.operation) return null;
    const token = ++this.epoch;
    const controller = new AbortController();
    this.operation = controller;
    this.emit({ phase: "submitting", error: null });
    try {
      const response = await this.withDeadline(this.deadlines.enqueueMs, signal =>
        this.api.enhancePrompt!(projectId, prompt, AbortSignal.any([controller.signal, signal])), controller.signal);
      if (this.disposed || token !== this.epoch) return null;
      if (typeof response?.enhancedPrompt !== "string" || !response.enhancedPrompt.trim() || promptLength(response.enhancedPrompt) > PROMPT_MAX_LENGTH) {
        this.emit({ phase: "idle", error: { kind: "enhance", code: "invalid_response" } });
        return null;
      }
      this.emit({ phase: "idle", error: null });
      return response;
    } catch (error) {
      if (this.disposed || token !== this.epoch) return null;
      this.emit({
        phase: "idle",
        error: { kind: "enhance", code: kindOf(error) === "timeout" ? "timeout" : codeOf(error) ?? kindOf(error) ?? "enhanceFailed", status: statusOf(error) },
      });
      return null;
    } finally {
      if (this.operation === controller) this.operation = null;
    }
  }

  /** Abort in-flight work and clear timers without tearing down the instance (React remount). */
  cancelPending() {
    this.disposeOperation();
    this.clearPollTimers();
  }

  dispose() {
    this.disposed = true;
    this.disposeOperation();
    this.clearPollTimers();
    this.listeners.clear();
    this.scope = null;
  }
}

export function createImageGenerationWorkflow(deps: ImageWorkflowDeps): ImageGenerationWorkflow {
  return new ImageGenerationWorkflow(deps);
}
