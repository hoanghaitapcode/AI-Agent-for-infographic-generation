import { useEffect, useMemo, useRef, useState } from "react";
import { getMe } from "@/features/auth/api";
import { analysisLogoutMarker, observeSessionChanges } from "@/features/auth/session-change";
import { APIError } from "@/lib/api/client";
import { createTimedRequest } from "@/lib/api/request";
import type { BatchCapability } from "./batch/api";
import { planningApi, verifySourceResponse, type Analysis, type AnalysisRequest, type Brief, type BriefContent, type Direction, type DirectionRequest, type DirectionSet, type Job, type Source, type Workspace, type WorkspaceRequest } from "./api";

export const defaultBrief: BriefContent = {
  goal: "summarize", audience: "Người đọc phổ thông", detail: "standard",
  contentLanguage: "vi", desiredPageCount: "auto", mustKeepNotes: [],
};

type SourceDraft = { title: string; text: string };
type BriefDraft = Omit<BriefContent, "mustKeepNotes"> & { notes: string };
type Drafts = { source: SourceDraft; brief: BriefDraft };
type Loaded = {
  workspace: Workspace; enabled: boolean; source: Source | null;
  brief: Brief | null; active: Analysis | null; directions: DirectionSet | null;
  savedDirection: Direction | null; userId: string;
  // Absent when the backend has no generation batches (S4-07).
  batch: BatchCapability | null;
};
type Save =
  | { kind: "source"; body: SourceDraft & { parentSourceId: string | null; idempotencyKey: string } }
  | { kind: "brief"; body: { content: BriefContent; idempotencyKey: string } };
type PendingSave = { baseVersion: number; createdAt?: number; request?: Save; bind?: WorkspaceRequest };
// S4-01b: one durable url_import attempt. The key is created with the attempt
// and reused for retries; a new URL or a terminal failure starts a new one.
type UrlAttempt = { url: string; idempotencyKey: string; baseWorkspaceVersion: number; createdAt: number };
type DirectionDraft = {
  analysisId: string; briefId: string; createdAt: number;
  request?: DirectionRequest; setId?: string; selectedId: string | null;
};
type Backup = {
  drafts?: Partial<Drafts>; attempt?: AnalysisRequest; save?: PendingSave;
  directions?: DirectionDraft; urlDraft?: string; urlAttempt?: UrlAttempt; logoutMarker?: string | null;
};
type Candidate = { analysis: Analysis; baseWorkspaceVersion: number };
type Conflict = { workspace: Workspace; source: Source | null };

function briefDraft(brief: BriefContent): BriefDraft {
  return {
    goal: brief.goal, audience: brief.audience, detail: brief.detail,
    contentLanguage: brief.contentLanguage, desiredPageCount: brief.desiredPageCount,
    notes: brief.mustKeepNotes.join("\n"),
  };
}

function savedDrafts(source: Source | null, brief: Brief | null): Drafts {
  return { source: { title: source?.title ?? "", text: source?.text ?? "" }, brief: briefDraft(brief ?? defaultBrief) };
}

function changedDrafts(drafts: Drafts, saved: Drafts): Partial<Drafts> | undefined {
  const next: Partial<Drafts> = {};
  if (JSON.stringify(drafts.source) !== JSON.stringify(saved.source)) next.source = drafts.source;
  if (JSON.stringify(drafts.brief) !== JSON.stringify(saved.brief)) next.brief = drafts.brief;
  return next.source || next.brief ? next : undefined;
}

function sameAttempt(attempt: AnalysisRequest, workspace: Workspace) {
  return attempt.sourceId === workspace.sourceId && attempt.briefId === workspace.briefId &&
    attempt.baseWorkspaceVersion === workspace.version;
}

function fromJob(job: Job): AnalysisRequest {
  return { ...job.inputRefs, baseWorkspaceVersion: job.baseWorkspaceVersion, idempotencyKey: job.idempotencyKey };
}

function errorCode(error: unknown) {
  if (error instanceof APIError) return error.status === 0 ? "unconfirmed" : error.status === 401 ? "unauthenticated" : error.code;
  return "unconfirmed";
}

function requestRejected(error: unknown) {
  return error instanceof APIError && error.status >= 400 && error.status < 500 &&
    error.status !== 429 && error.code !== "request_in_progress";
}

function bindCommitted(workspace: Workspace, request: WorkspaceRequest) {
  return workspace.version > request.baseWorkspaceVersion && workspace.sourceId === request.sourceId &&
    workspace.briefId === request.briefId && workspace.analysisId === request.analysisId &&
    workspace.directionSetId === request.directionSetId && workspace.directionId === request.directionId;
}

function mutationExpired(createdAt: number | undefined) {
  return createdAt !== undefined && Date.now() - createdAt > 7 * 24 * 60 * 60 * 1000;
}

function validDirections(set: DirectionSet, workspace: Workspace, analysis: Analysis | null) {
  return set.projectId === workspace.projectId && set.artifactId === workspace.artifactId &&
    set.analysisId === workspace.analysisId && set.briefId === workspace.briefId && set.catalogVersion === "s4-r1" &&
    Array.isArray(set.options) && set.options.length > 0 && set.options.length <= 3 &&
    set.options.every(option => option.supportingUnitIds.length > 0 &&
      option.supportingUnitIds.every(id => analysis?.units.some(unit => unit.id === id))) &&
    Array.isArray(set.unavailable);
}

function storageKey(userId: string, projectId: string, artifactId: string) {
  return `infocraft:analysis:${userId}:${projectId}:${artifactId}`;
}

function readBackup(key: string): Backup {
  try {
    const backup: Backup = JSON.parse(sessionStorage.getItem(key) ?? "{}") ?? {};
    return (backup.logoutMarker ?? null) === analysisLogoutMarker() ? backup : {};
  } catch { return {}; }
}

function saveBackup(key: string, patch: Partial<Backup>) {
  try {
    const backup = { ...readBackup(key), ...patch, logoutMarker: analysisLogoutMarker() };
    if (backup.drafts || backup.attempt || backup.save || backup.directions ||
      backup.urlDraft || backup.urlAttempt) sessionStorage.setItem(key, JSON.stringify(backup));
    else sessionStorage.removeItem(key);
  } catch { /* The current tab still keeps its live form and job state. */ }
}

async function userId() {
  const timed = createTimedRequest(10_000);
  try {
    const user = await getMe(timed.signal);
    timed.signal.throwIfAborted();
    return user.id;
  } finally { timed.finish(); }
}

export function usePlanning(projectId: string, artifactId: string) {
  const api = useMemo(() => planningApi({ projectId, artifactId }), [projectId, artifactId]);
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [drafts, setDrafts] = useState<Drafts>(() => savedDrafts(null, null));
  const [job, setJob] = useState<Job | null>(null);
  const [candidate, setCandidate] = useState<Candidate | null>(null);
  const [pendingAttempt, setPendingAttempt] = useState<AnalysisRequest | null>(null);
  const [pendingSave, setPendingSave] = useState<PendingSave | null>(null);
  const [directionDraft, setDirectionDraft] = useState<DirectionDraft | null>(null);
  const [sourceRecovery, setSourceRecovery] = useState<SourceDraft | null>(null);
  const [conflict, setConflict] = useState<Conflict | null>(null);
  const [savingKind, setSavingKind] = useState<Save["kind"] | null>(null);
  const [urlDraft, setUrlDraftState] = useState("");
  const [urlAttempt, setUrlAttempt] = useState<UrlAttempt | null>(null);
  const [urlJob, setUrlJob] = useState<Job | null>(null);
  const [urlWaiting, setUrlWaiting] = useState(false);
  const [urlPreview, setUrlPreview] = useState<Source | null>(null);
  const [urlPreviewDraft, setUrlPreviewDraft] = useState<SourceDraft | null>(null);
  const [urlBound, setUrlBound] = useState(false);
  const [urlError, setUrlError] = useState<string | null>(null);
  const [waiting, setWaiting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pollInterrupted, setPollInterrupted] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [reloadVersion, setReloadVersion] = useState(0);
  const [pollVersion, setPollVersion] = useState(0);
  const state = useRef<Loaded | null>(null);
  const scopeEpoch = useRef(0);
  const writing = useRef(false);

  useEffect(() => {
    const epoch = ++scopeEpoch.current;
    const current = () => scopeEpoch.current === epoch;
    const invalidate = () => { if (current()) ++scopeEpoch.current; };
    const stopObserving = observeSessionChanges(loggedOut => {
      const previous = state.current;
      if (loggedOut && previous) saveBackup(storageKey(previous.userId, projectId, artifactId), {
        drafts: undefined, attempt: undefined, save: undefined, directions: undefined,
        urlDraft: undefined, urlAttempt: undefined,
      });
      ++scopeEpoch.current;
      state.current = null;
      writing.current = false;
      setLoaded(null);
      setDrafts(savedDrafts(null, null));
      setJob(null);
      setCandidate(null);
      setWaiting(false);
      setPendingAttempt(null);
      setPendingSave(null);
      setDirectionDraft(null);
      setSourceRecovery(null);
      setConflict(null);
      setSavingKind(null);
      setUrlDraftState("");
      setUrlAttempt(null);
      setUrlJob(null);
      setUrlWaiting(false);
      setUrlPreview(null);
      setUrlPreviewDraft(null);
      setUrlBound(false);
      setUrlError(null);
      setBusy(false);
      setError(null);
      setPollInterrupted(false);
      setLoading(true);
      setReloadVersion(value => value + 1);
    });

    async function load() {
      try {
        const [owner, response] = await Promise.all([userId(), api.workspace()]);
        if (!current()) return;
        const { workspace } = response;
        if (workspace.projectId !== projectId || workspace.artifactId !== artifactId) throw new Error("scope");
        const enabled = response.articlePlanning?.enabled === true && response.articlePlanning.schemaVersion === 1;
        const key = storageKey(owner, projectId, artifactId);
        const backup = readBackup(key);
        const restoredDirection = backup.directions?.analysisId === workspace.analysisId &&
          backup.directions?.briefId === workspace.briefId ? backup.directions : null;
        const directionSetId = restoredDirection?.setId ?? workspace.directionSetId;
        const [sourceResponse, briefResponse, activeResponse] = await Promise.all([
          workspace.sourceId ? api.source(workspace.sourceId) : null,
          workspace.briefId ? api.brief(workspace.briefId) : null,
          workspace.analysisId ? api.analysis(workspace.analysisId) : null,
        ]);
        if (!current()) return;
        const [directionResponse, savedDirectionResponse] = await Promise.all([
          directionSetId ? api.directions(directionSetId) : null,
          workspace.directionSetId && workspace.directionSetId !== directionSetId ? api.directions(workspace.directionSetId) : null,
        ]);
        if (!current()) return;
        if ((directionResponse && !validDirections(directionResponse.directionSet, workspace, activeResponse?.analysis ?? null)) ||
          (savedDirectionResponse && !validDirections(savedDirectionResponse.directionSet, workspace, activeResponse?.analysis ?? null))) {
          throw new Error("directions");
        }
        const value: Loaded = {
          workspace, enabled, userId: owner, batch: response.generationBatch ?? null, source: sourceResponse?.source ?? null,
          brief: briefResponse?.brief ?? null, active: activeResponse?.analysis ?? null,
          directions: directionResponse?.directionSet ?? null,
          savedDirection: (savedDirectionResponse ?? directionResponse)?.directionSet.options.find(option =>
            workspace.directionId === option.id && Boolean(workspace.directionSetId)) ?? null,
        };
        const saved = savedDrafts(value.source, value.brief);
        const recoveredDrafts = { ...saved, ...backup.drafts };
        let savedOperation = backup.save ?? null;
        let detectedConflict = false;
        if (savedOperation?.bind && bindCommitted(workspace, savedOperation.bind)) {
          const field = savedOperation.request?.kind;
          if (field) Object.assign(recoveredDrafts, { [field]: saved[field] });
          savedOperation = null;
          saveBackup(key, { drafts: changedDrafts(recoveredDrafts, saved), save: undefined, attempt: undefined });
        } else if (mutationExpired(savedOperation?.createdAt) || (restoredDirection?.request && mutationExpired(restoredDirection.createdAt))) {
          setError("pending_expired");
        } else if (savedOperation && workspace.version !== savedOperation.baseVersion) {
          setError("workspace_conflict");
          detectedConflict = true;
        }
        // A local draft that differs from the stored source is offered as a
        // choice; the server source is never replaced silently.
        const recovery = value.source && (recoveredDrafts.source.title !== saved.source.title ||
          recoveredDrafts.source.text !== saved.source.text) ? recoveredDrafts.source : null;
        const attempt = backup.attempt && sameAttempt(backup.attempt, workspace) ? backup.attempt : null;
        state.current = value;
        setLoaded(value);
        setDrafts(recoveredDrafts);
        setPendingSave(savedOperation);
        setSourceRecovery(recovery);
        setConflict(detectedConflict ? { workspace, source: value.source } : null);
        if (restoredDirection && workspace.directionSetId === restoredDirection.setId &&
          workspace.directionId === restoredDirection.selectedId) {
          setDirectionDraft(null);
          saveBackup(key, { directions: undefined });
        } else {
          setDirectionDraft(restoredDirection);
          if (!restoredDirection) saveBackup(key, { directions: undefined });
        }
        setPendingAttempt(attempt);
        // S4-01b: recover a saved URL import attempt by kind + key. Resume
        // means GET — never re-create the job.
        setUrlDraftState(backup.urlDraft ?? "");
        if (backup.urlAttempt && !mutationExpired(backup.urlAttempt.createdAt)) {
          try {
            const { items } = await api.jobs("url_import", backup.urlAttempt.idempotencyKey);
            if (!current()) return;
            const recovered = items.find(item => item.kind === "url_import" &&
              item.projectId === projectId && item.artifactId === artifactId);
            if (!recovered) {
              setUrlAttempt(null);
              saveBackup(key, { urlAttempt: undefined });
            } else {
              setUrlAttempt(backup.urlAttempt);
              setUrlJob(recovered);
              if (recovered.status === "succeeded" && recovered.result?.resourceType === "source") {
                const { source: imported } = await api.source(recovered.result.id);
                if (!current()) return;
                if (imported.projectId !== projectId || imported.artifactId !== artifactId ||
                  imported.id !== recovered.result.id) throw new Error("scope");
                setUrlPreview(imported);
                setUrlPreviewDraft({ title: imported.title, text: imported.text });
                setUrlBound(workspace.sourceId === imported.id);
                setUrlWaiting(false);
                setUrlError(null);
              } else if (recovered.status === "failed") {
                setUrlWaiting(false);
                setUrlError(recovered.error?.code ?? "unconfirmed");
              } else {
                setUrlWaiting(true);
                setUrlError(null);
              }
            }
          } catch {
            /* Keep the attempt; the next load resumes it with GET. */
          }
        } else if (backup.urlAttempt) {
          setUrlAttempt(null);
          saveBackup(key, { urlAttempt: undefined });
          setUrlError("pending_expired");
        }
        if (workspace.sourceId && workspace.briefId) {
          try {
            const { items } = await api.jobs("analysis", attempt?.idempotencyKey);
            if (!current() || state.current?.workspace !== workspace || writing.current) return;
            const recovered = items.find(item => item.kind === "analysis" && item.projectId === projectId &&
              item.artifactId === artifactId && sameAttempt(fromJob(item), workspace) &&
              (!attempt || item.idempotencyKey === attempt.idempotencyKey));
            if (recovered) {
              setJob(recovered);
              setPendingAttempt(null);
              setWaiting(recovered.status !== "failed" && recovered.status !== "cancelled");
            } else if (attempt) {
              setError("unconfirmed");
            }
          } catch (issue) {
            if (current() && state.current?.workspace === workspace && !writing.current) setError(errorCode(issue));
          }
        }
        if (current()) setLoading(false);
      } catch (issue) {
        if (current()) { setError(errorCode(issue)); setLoading(false); }
      }
    }
    void load();
    return () => {
      invalidate();
      stopObserving();
    };
  }, [api, artifactId, projectId, reloadVersion]);

  const jobId = job?.id;
  useEffect(() => {
    if (!jobId || !waiting) return;
    const context = state.current;
    if (!context) return;
    const epoch = scopeEpoch.current;
    const expiresAt = Date.now() + 180_000;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;
    const current = () => !stopped && scopeEpoch.current === epoch && state.current?.workspace === context.workspace;

    async function check() {
      if (!current() || !context) return;
      try {
        const { job: snapshot } = await api.job(jobId!);
        if (!current()) return;
        if (snapshot.id !== jobId || snapshot.kind !== "analysis" || snapshot.projectId !== projectId ||
          snapshot.artifactId !== artifactId || !sameAttempt(fromJob(snapshot), context.workspace)) throw new Error("scope");
        if (snapshot.status !== "queued" && snapshot.status !== "running") {
          const resultId = snapshot.status === "succeeded" && snapshot.result?.resourceType === "analysis" ? snapshot.result.id : null;
          if (snapshot.status === "succeeded" && !resultId) throw new Error("result");
          if (resultId) {
            const { analysis } = await api.analysis(resultId);
            if (!current()) return;
            if (analysis.id !== resultId || analysis.projectId !== projectId || analysis.artifactId !== artifactId ||
              analysis.sourceId !== context.workspace.sourceId || analysis.briefId !== context.workspace.briefId) throw new Error("result");
            setCandidate({ analysis, baseWorkspaceVersion: snapshot.baseWorkspaceVersion });
          }
          setJob(snapshot);
          setWaiting(false);
          return;
        }
        setJob(snapshot);
        if (Date.now() + 1500 >= expiresAt) { setWaiting(false); setPollInterrupted(true); }
        else timer = setTimeout(() => void check(), 1500);
      } catch (issue) {
        if (current()) { setError(errorCode(issue)); setWaiting(false); setPollInterrupted(true); }
      }
    }
    timer = setTimeout(() => void check(), pollVersion ? 0 : 1500);
    return () => { stopped = true; clearTimeout(timer); };
  }, [api, artifactId, jobId, pollVersion, projectId, waiting]);

  // S4-01b: poll the url_import job while the user waits. Stopping only ends
  // this polling — the server job keeps running and resume is always a GET.
  const urlJobId = urlJob?.id;
  useEffect(() => {
    if (!urlJobId || !urlWaiting) return;
    const epoch = scopeEpoch.current;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;
    const current = () => !stopped && scopeEpoch.current === epoch;
    async function check() {
      if (!current()) return;
      try {
        const { job: snapshot } = await api.job(urlJobId!);
        if (!current()) return;
        if (snapshot.kind !== "url_import" || snapshot.projectId !== projectId ||
          snapshot.artifactId !== artifactId || snapshot.id !== urlJobId) throw new Error("scope");
        setUrlJob(snapshot);
        if (snapshot.status === "succeeded" && snapshot.result?.resourceType === "source") {
          const { source: imported } = await api.source(snapshot.result.id);
          if (!current()) return;
          if (imported.projectId !== projectId || imported.artifactId !== artifactId ||
            imported.id !== snapshot.result.id) throw new Error("scope");
          setUrlPreview(imported);
          setUrlPreviewDraft({ title: imported.title, text: imported.text });
          setUrlBound(state.current?.workspace.sourceId === imported.id);
          setUrlWaiting(false);
          setUrlError(null);
          return;
        }
        if (snapshot.status === "failed" || snapshot.status === "cancelled") {
          setUrlWaiting(false);
          setUrlError(snapshot.error?.code ?? "unconfirmed");
          return;
        }
        timer = setTimeout(() => void check(), 1500);
      } catch (issue) {
        if (current()) { setUrlWaiting(false); setUrlError(errorCode(issue)); }
      }
    }
    timer = setTimeout(() => void check(), 1500);
    return () => { stopped = true; if (timer) clearTimeout(timer); };
  }, [api, artifactId, projectId, urlJobId, urlWaiting]);

  function updateDrafts(next: Drafts) {
    setDrafts(next);
    const current = state.current;
    if (current) saveBackup(storageKey(current.userId, projectId, artifactId), {
      drafts: changedDrafts(next, savedDrafts(current.source, current.brief)),
    });
  }

  async function mutate(action: (context: Loaded, current: () => boolean) => Promise<void>) {
    const context = state.current;
    if (!context || writing.current) return;
    const epoch = scopeEpoch.current;
    const current = () => scopeEpoch.current === epoch;
    writing.current = true;
    setBusy(true);
    setError(null);
    try { await action(context, current); } catch (issue) {
      if (current()) setError(errorCode(issue));
    } finally {
      if (current()) { writing.current = false; setBusy(false); }
    }
  }

  function bindBody(workspace: Workspace, refs: Partial<WorkspaceRequest>): WorkspaceRequest {
    return {
      sourceId: workspace.sourceId, briefId: workspace.briefId, analysisId: null,
      directionSetId: null, directionId: null, ...refs, baseWorkspaceVersion: workspace.version,
      idempotencyKey: crypto.randomUUID(),
    };
  }

  // A 409 must show what the server has before the user may adopt the local
  // version; never overwrite silently.
  async function refreshConflict(current: () => boolean, fallback: Loaded) {
    try {
      const response = await api.workspace();
      if (!current()) return;
      const serverSource = response.workspace.sourceId ? (await api.source(response.workspace.sourceId)).source : null;
      if (!current()) return;
      setConflict({ workspace: response.workspace, source: serverSource });
    } catch {
      if (current()) setConflict({ workspace: fallback.workspace, source: fallback.source });
    }
  }

  // Bookkeeping shared by a successful bind of the source/brief/URL
  // operation. Bind-only operations (URL confirmation) leave both text drafts
  // untouched; only the explicitly saved field is reset to its server value.
  async function applyBound(context: Loaded, current: () => boolean, workspace: Workspace,
    operation: PendingSave, source: Source | null, brief: Brief | null): Promise<boolean> {
    const [sourceResult, briefResult] = await Promise.all([
      workspace.sourceId && source?.id !== workspace.sourceId ? api.source(workspace.sourceId) : null,
      workspace.briefId && brief?.id !== workspace.briefId ? api.brief(workspace.briefId) : null,
    ]);
    if (!current()) return false;
    const next = {
      ...context, workspace, source: sourceResult?.source ?? source,
      brief: briefResult?.brief ?? brief, active: null, directions: null, savedDirection: null,
    };
    const reset = savedDrafts(next.source, next.brief);
    const kind = operation.request?.kind;
    const nextDrafts = kind === "source"
      ? { ...drafts, source: reset.source }
      : kind === "brief"
        ? { ...drafts, brief: reset.brief }
        : drafts;
    state.current = next;
    setLoaded(next);
    setDrafts(nextDrafts);
    setPendingSave(null);
    setDirectionDraft(null);
    setPendingAttempt(null);
    setCandidate(null);
    setJob(null);
    setWaiting(false);
    setPollInterrupted(false);
    setSourceRecovery(null);
    setConflict(null);
    saveBackup(storageKey(context.userId, projectId, artifactId), {
      drafts: changedDrafts(nextDrafts, reset), attempt: undefined, save: undefined, directions: undefined,
    });
    return true;
  }

  async function finishBind(context: Loaded, current: () => boolean, operation: PendingSave,
    source: Source | null, brief: Brief | null): Promise<boolean> {
    if (!operation.bind) return false;
    const { workspace } = await api.bind(operation.bind);
    if (!current()) return false;
    return applyBound(context, current, workspace, operation, source, brief);
  }

  function save(kind: Save["kind"], content?: BriefContent) {
    return mutate(async (context, current) => {
      if (!context.enabled) return;
      setSavingKind(kind);
      try {
        const key = storageKey(context.userId, projectId, artifactId);
        const request: Save = kind === "source"
          ? { kind, body: { ...drafts.source, parentSourceId: context.source?.id ?? null, idempotencyKey: crypto.randomUUID() } }
          : { kind, body: { content: content!, idempotencyKey: crypto.randomUUID() } };
        let operation = pendingSave ?? { request, baseVersion: context.workspace.version, createdAt: Date.now() };
        if (mutationExpired(operation.createdAt)) { setError("pending_expired"); return; }
        if (operation.baseVersion !== context.workspace.version) {
          setError("workspace_conflict");
          await refreshConflict(current, context);
          return;
        }
        const keep = (value: PendingSave) => {
          operation = value;
          setPendingSave(value);
          saveBackup(key, { save: value });
        };
        keep(operation);
        let source = context.source;
        let brief = context.brief;
        if (!operation.bind) {
          if (operation.request?.kind === "source") {
            const result = await api.createSource(operation.request.body);
            if (!current()) return;
            await verifySourceResponse(result.source, { projectId, artifactId });
            source = result.source;
            keep({ ...operation, bind: bindBody(context.workspace, { sourceId: source.id }) });
          } else if (operation.request?.kind === "brief") {
            const result = await api.createBrief(operation.request.body);
            if (!current()) return;
            brief = result.brief;
            keep({ ...operation, bind: bindBody(context.workspace, { briefId: brief.id }) });
          }
        }
        if (!operation.bind) return;
        try {
          await finishBind(context, current, operation, source, brief);
        } catch (issue) {
          if (issue instanceof APIError && issue.code === "workspace_conflict") await refreshConflict(current, context);
          throw issue;
        }
      } finally {
        setSavingKind(null);
      }
    });
  }

  // After a 409 the created snapshot stays readable and the local draft stays
  // in the form; this binds it once the user explicitly chooses the local
  // version against the refreshed server state.
  function adoptLocalVersion() {
    return mutate(async (context, current) => {
      const operation = pendingSave;
      if (!context.enabled || !operation || (!operation.request && !operation.bind)) return;
      // Analysis and direction binds keep the reload-only path; only snapshots
      // (request-driven) and URL confirmations (bind-only) can be adopted.
      if (!operation.request && operation.bind?.analysisId) return;
      if (mutationExpired(operation.createdAt)) { setError("pending_expired"); return; }
      const key = storageKey(context.userId, projectId, artifactId);
      const response = await api.workspace();
      if (!current()) return;
      const fresh = response.workspace;
      if (fresh.projectId !== projectId || fresh.artifactId !== artifactId) throw new Error("scope");
      const kind = operation.request?.kind;
      const refs: Partial<WorkspaceRequest> = kind === "source"
        ? { sourceId: operation.bind?.sourceId ?? null }
        : kind === "brief"
          ? { briefId: operation.bind?.briefId ?? null }
          : { sourceId: operation.bind?.sourceId ?? null };
      const alreadyBound = Boolean(refs.sourceId && fresh.sourceId === refs.sourceId) ||
        Boolean(refs.briefId && fresh.briefId === refs.briefId);
      let source = context.source;
      let brief = context.brief;
      let nextOp: PendingSave = { ...operation, baseVersion: fresh.version };
      if (!alreadyBound) {
        if (!nextOp.bind) {
          if (!operation.request) return;
          if (kind === "source") {
            const result = await api.createSource(operation.request.body);
            if (!current()) return;
            await verifySourceResponse(result.source, { projectId, artifactId });
            source = result.source;
          } else {
            const result = await api.createBrief(operation.request.body);
            if (!current()) return;
            brief = result.brief;
          }
          nextOp = { ...nextOp, bind: bindBody(fresh, kind === "source" ? { sourceId: source!.id } : { briefId: brief!.id }) };
        } else {
          // Same operation: keep its idempotency key, refresh only the base
          // version and the references that belong to the server.
          nextOp = { ...nextOp, bind: { ...bindBody(fresh, refs as Partial<WorkspaceRequest>), idempotencyKey: nextOp.bind.idempotencyKey } };
        }
        setPendingSave(nextOp);
        saveBackup(key, { save: nextOp });
        try {
          await finishBind(context, current, nextOp, source, brief);
        } catch (issue) {
          if (issue instanceof APIError && issue.code === "workspace_conflict") await refreshConflict(current, context);
          throw issue;
        }
        return;
      }
      // A lost response already committed this bind; only the local state was behind.
      await applyBound(context, current, fresh, nextOp, source, brief);
    });
  }

  function keepLocalDraft() {
    setSourceRecovery(null);
  }

  function useServerSource() {
    const context = state.current;
    if (!context) return;
    const saved = savedDrafts(context.source, context.brief);
    const nextDrafts = { ...drafts, source: saved.source };
    setDrafts(nextDrafts);
    setSourceRecovery(null);
    saveBackup(storageKey(context.userId, projectId, artifactId), { drafts: changedDrafts(nextDrafts, saved) });
  }

  function start(checkOnly = false) {
    return mutate(async (context, current) => {
      const { workspace } = context;
      if (!workspace.sourceId || !workspace.briefId || (!context.enabled && !checkOnly)) return;
      const payload = pendingAttempt ?? {
        sourceId: workspace.sourceId, briefId: workspace.briefId,
        baseWorkspaceVersion: workspace.version, idempotencyKey: crypto.randomUUID(),
      };
      if (!sameAttempt(payload, workspace)) return;
      const key = storageKey(context.userId, projectId, artifactId);
      setPendingAttempt(payload);
      saveBackup(key, { attempt: payload });
      setPollInterrupted(false);
      const found = checkOnly || pendingAttempt ? (await api.jobs("analysis", payload.idempotencyKey)).items[0] : undefined;
      if (!current()) return;
      if (checkOnly && !found) { setError("unconfirmed"); return; }
      let next = found;
      if (!next) {
        try { next = (await api.enqueue(payload)).job; } catch (issue) {
          if (current() && requestRejected(issue)) {
            setPendingAttempt(null);
            saveBackup(key, { attempt: undefined });
          }
          throw issue;
        }
      }
      if (!current()) return;
      if (next.kind !== "analysis" || next.projectId !== projectId || next.artifactId !== artifactId ||
        next.idempotencyKey !== payload.idempotencyKey || !sameAttempt(fromJob(next), workspace)) throw new Error("scope");
      setPendingAttempt(null);
      setCandidate(null);
      setJob(next);
      setWaiting(next.status !== "failed" && next.status !== "cancelled");
    });
  }

  function bindAnalysis() {
    return mutate(async (context, current) => {
      if (!candidate || context.workspace.version !== candidate.baseWorkspaceVersion ||
        context.workspace.sourceId !== candidate.analysis.sourceId || context.workspace.briefId !== candidate.analysis.briefId) return;
      const key = storageKey(context.userId, projectId, artifactId);
      const operation = pendingSave ?? {
        baseVersion: context.workspace.version, createdAt: Date.now(),
        bind: bindBody(context.workspace, { analysisId: candidate.analysis.id }),
      };
      if (mutationExpired(operation.createdAt)) { setError("pending_expired"); return; }
      if (!operation.bind) return;
      setPendingSave(operation);
      saveBackup(key, { save: operation });
      const { workspace } = await api.bind(operation.bind);
      if (!current()) return;
      const next = { ...context, workspace, active: candidate.analysis, directions: null, savedDirection: null };
      state.current = next;
      setLoaded(next);
      setCandidate(null);
      setJob(null);
      setPendingSave(null);
      setDirectionDraft(null);
      saveBackup(key, { attempt: undefined, save: undefined, directions: undefined });
    });
  }

  function requestDirections() {
    return mutate(async (context, current) => {
      const { workspace, active } = context;
      if (!context.enabled || !active || active.id !== workspace.analysisId || !workspace.briefId || pendingSave) return;
      const draft = directionDraft ?? {
        analysisId: active.id, briefId: workspace.briefId, createdAt: Date.now(), selectedId: null,
        request: {
          analysisId: active.id, briefId: workspace.briefId,
          baseWorkspaceVersion: workspace.version, idempotencyKey: crypto.randomUUID(),
        },
      };
      if (draft.analysisId !== workspace.analysisId || draft.briefId !== workspace.briefId || !draft.request) return;
      if (mutationExpired(draft.createdAt)) { setError("pending_expired"); return; }
      const key = storageKey(context.userId, projectId, artifactId);
      setDirectionDraft(draft);
      saveBackup(key, { directions: draft });
      try {
        const { directionSet } = await api.createDirections(draft.request);
        if (!current()) return;
        if (!validDirections(directionSet, workspace, active)) throw new Error("directions");
        const nextDraft = { ...draft, request: undefined, setId: directionSet.id };
        const next = { ...context, directions: directionSet };
        state.current = next;
        setLoaded(next);
        setDirectionDraft(nextDraft);
        saveBackup(key, { directions: nextDraft });
      } catch (issue) {
        if (current() && requestRejected(issue)) {
          setDirectionDraft(null);
          saveBackup(key, { directions: undefined });
        }
        throw issue;
      }
    });
  }

  function selectDirection(selectedId: string | null) {
    const context = state.current;
    if (!context?.active || !context.directions || writing.current || pendingSave) return;
    if (selectedId !== null && !context.directions.options.some(option => option.id === selectedId)) return;
    const next: DirectionDraft = {
      analysisId: context.active.id, briefId: context.active.briefId,
      setId: context.directions.id, createdAt: Date.now(), selectedId,
    };
    setDirectionDraft(next);
    saveBackup(storageKey(context.userId, projectId, artifactId), { directions: next });
  }

  async function saveDirection() {
    let succeeded = false;
    await mutate(async (context, current) => {
      const { workspace, directions } = context;
      const selected = directionDraft ? directionDraft.selectedId : workspace.directionId;
      if (!context.enabled || !directions || !selected || !directions.options.some(option => option.id === selected) ||
        !validDirections(directions, workspace, context.active)) return;
      if (workspace.directionSetId === directions.id && workspace.directionId === selected && !pendingSave) {
        succeeded = true;
        return;
      }
      const operation = pendingSave ?? {
        baseVersion: workspace.version, createdAt: Date.now(),
        bind: bindBody(workspace, { analysisId: workspace.analysisId, directionSetId: directions.id, directionId: selected }),
      };
      if (mutationExpired(operation.createdAt)) { setError("pending_expired"); return; }
      if (!operation.bind || operation.bind.directionSetId !== directions.id ||
        operation.bind.directionId !== selected || operation.baseVersion !== workspace.version) {
        setError("workspace_conflict");
        return;
      }
      const key = storageKey(context.userId, projectId, artifactId);
      setPendingSave(operation);
      saveBackup(key, { save: operation });
      const { workspace: saved } = await api.bind(operation.bind);
      if (!current()) return;
      const next = { ...context, workspace: saved, savedDirection: directions.options.find(option => option.id === saved.directionId) ?? null };
      state.current = next;
      setLoaded(next);
      setDirectionDraft(null);
      setPendingSave(null);
      saveBackup(key, { save: undefined, directions: undefined });
      succeeded = true;
    });
    return succeeded;
  }

  function retrySave() {
    if (pendingSave?.request) return save(pendingSave.request.kind);
    if (pendingSave?.bind?.directionSetId) return saveDirection();
    return bindAnalysis();
  }

  function reload() {
    const current = state.current;
    if (current) saveBackup(storageKey(current.userId, projectId, artifactId), {
      drafts: changedDrafts(drafts, savedDrafts(current.source, current.brief)), save: undefined, attempt: undefined,
      urlDraft: urlDraft || undefined,
      directions: directionDraft?.request && mutationExpired(directionDraft.createdAt)
        ? undefined : directionDraft ?? undefined,
    });
    setError(null);
    setJob(null);
    setWaiting(false);
    setCandidate(null);
    setPendingSave(null);
    setPendingAttempt(null);
    setConflict(null);
    setPollInterrupted(false);
    setLoading(true);
    setReloadVersion(value => value + 1);
  }

  function checkStatus() {
    if (pendingAttempt) return void start(true);
    setError(null);
    setPollInterrupted(false);
    setPollVersion(value => value + 1);
    setWaiting(true);
  }

  // S4-01b: the FE mirror of the enqueue syntax rules. The backend re-validates
  // every rule and owns the network policy; this only disables the button.
  function validImportDraft(value: string): boolean {
    if (!value || /[\s\x00-\x1f]/.test(value)) return false;
    let parsed: URL;
    try { parsed = new URL(value); } catch { return false; }
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return false;
    if (parsed.username || parsed.password) return false;
    // WHATWG normalization already strips default ports; anything left is off-scheme.
    if (parsed.port !== "" || !parsed.hostname) return false;
    return true;
  }

  function setUrlDraft(value: string) {
    setUrlDraftState(value);
    const current = state.current;
    if (current) saveBackup(storageKey(current.userId, projectId, artifactId), { urlDraft: value || undefined });
  }

  // Reserves (or resumes) one url_import job. The attempt's idempotency key is
  // created once: timeouts and double clicks replay it; a terminal result or a
  // different URL starts a fresh attempt with a new key.
  function startUrlImport() {
    return mutate(async (context, current) => {
      if (!context.enabled) return;
      const value = urlDraft.trim();
      if (!validImportDraft(value)) { setUrlError("invalid_url"); return; }
      const key = storageKey(context.userId, projectId, artifactId);
      const inFlight = urlJob && (urlJob.status === "queued" || urlJob.status === "running");
      const attempt: UrlAttempt = urlAttempt && urlAttempt.url === value && (inFlight || !urlJob)
        ? urlAttempt
        : { url: value, idempotencyKey: crypto.randomUUID(), baseWorkspaceVersion: context.workspace.version, createdAt: Date.now() };
      const freshAttempt = attempt !== urlAttempt;
      setUrlAttempt(attempt);
      saveBackup(key, { urlAttempt: attempt });
      setUrlError(null);
      if (freshAttempt) {
        // The old result stays in job history only; the preview on screen is
        // replaced solely when the new job succeeds.
        setUrlJob(null);
        setUrlWaiting(false);
      }
      try {
        const { job: created } = await api.urlImport({
          url: attempt.url, baseWorkspaceVersion: attempt.baseWorkspaceVersion,
          idempotencyKey: attempt.idempotencyKey,
        });
        if (!current()) return;
        if (created.kind !== "url_import" || created.idempotencyKey !== attempt.idempotencyKey ||
          created.projectId !== projectId || created.artifactId !== artifactId) throw new Error("scope");
        setUrlJob(created);
        setUrlWaiting(true);
        setUrlError(null);
      } catch (issue) {
        if (current() && requestRejected(issue) && !(issue instanceof APIError && issue.status === 429)) {
          // A definite rejection reserved nothing — drop the attempt so the
          // next click starts with a new key.
          setUrlAttempt(null);
          saveBackup(key, { urlAttempt: undefined });
        }
        if (current()) {
          setUrlError(issue instanceof APIError && issue.status === 401 ? "unauthenticated"
            : issue instanceof APIError && issue.code ? issue.code : "unconfirmed");
        }
      }
    });
  }

  function stopUrlWaiting() {
    // Stops the browser's polling only; it never claims the HTTP job stopped.
    setUrlWaiting(false);
  }

  function checkUrlStatus() {
    return mutate(async (_context, current) => {
      if (urlJob && (urlJob.status === "queued" || urlJob.status === "running")) {
        setUrlError(null);
        setUrlWaiting(true);
        return;
      }
      if (urlAttempt && !urlJob) {
        // An enqueue whose response was lost: recover with GET by key.
        const { items } = await api.jobs("url_import", urlAttempt.idempotencyKey);
        if (!current()) return;
        const found = items.find(item => item.kind === "url_import" &&
          item.projectId === projectId && item.artifactId === artifactId);
        if (!found) { setUrlError("unconfirmed"); return; }
        setUrlJob(found);
        setUrlError(null);
        setUrlWaiting(true);
      }
    });
  }

  // Terminal failure: the next fetch is a NEW attempt with a NEW key.
  function retryUrlImport() {
    setUrlAttempt(null);
    setUrlJob(null);
    setUrlError(null);
    const current = state.current;
    if (current) saveBackup(storageKey(current.userId, projectId, artifactId), { urlAttempt: undefined });
  }

  // User confirmation: bind the fetched snapshot (or an edited child of it).
  // Nothing binds automatically when the job merely succeeds.
  function confirmUrlSource() {
    return mutate(async (context, current) => {
      if (!context.enabled || !urlPreview || !urlPreviewDraft) return;
      const key = storageKey(context.userId, projectId, artifactId);
      const edited = urlPreviewDraft.title !== urlPreview.title || urlPreviewDraft.text !== urlPreview.text;
      let finalSource = urlPreview;
      let sourceId = urlPreview.id;
      if (edited) {
        const result = await api.createSource({
          title: urlPreviewDraft.title, text: urlPreviewDraft.text,
          parentSourceId: urlPreview.id, idempotencyKey: crypto.randomUUID(),
        });
        if (!current()) return;
        await verifySourceResponse(result.source, { projectId, artifactId });
        finalSource = result.source;
        sourceId = result.source.id;
      }
      const operation: PendingSave = {
        baseVersion: context.workspace.version, createdAt: Date.now(),
        bind: bindBody(context.workspace, { sourceId }),
      };
      setPendingSave(operation);
      saveBackup(key, { save: operation });
      let applied = false;
      try {
        applied = await finishBind(context, current, operation, finalSource, context.brief);
      } catch (issue) {
        if (issue instanceof APIError && issue.code === "workspace_conflict") await refreshConflict(current, context);
        throw issue;
      }
      if (!applied || !current()) return;
      setUrlPreview(finalSource);
      setUrlPreviewDraft({ title: finalSource.title, text: finalSource.text });
      setUrlBound(true);
      setUrlAttempt(null);
      setUrlDraftState("");
      // The text tab follows the newly bound source unless the user is in the
      // middle of a paste draft — switching methods must never lose it.
      const previousSaved = savedDrafts(context.source, context.brief);
      if (JSON.stringify(drafts.source) === JSON.stringify(previousSaved.source)) {
        const synced = { ...drafts, source: { title: finalSource.title, text: finalSource.text } };
        setDrafts(synced);
        saveBackup(key, { drafts: changedDrafts(synced, savedDrafts(finalSource, context.brief)) });
      }
      saveBackup(key, { urlAttempt: undefined, urlDraft: undefined });
    });
  }

  const changes = changedDrafts(drafts, savedDrafts(loaded?.source ?? null, loaded?.brief ?? null));
  const selectedDirectionId = directionDraft ? directionDraft.selectedId : loaded?.workspace.directionId ?? null;
  const directionDirty = Boolean(loaded && selectedDirectionId && (loaded.directions?.id !== loaded.workspace.directionSetId ||
    selectedDirectionId !== loaded.workspace.directionId));
  return {
    loaded, drafts, candidate, job, pendingAttempt, pendingSave, waiting, busy, error, loading, pollInterrupted,
    sourceRecovery, conflict, savingKind,
    urlDraft, urlAttempt, urlJob, urlWaiting, urlPreview, urlPreviewDraft, urlBound, urlError,
    selectedDirectionId, directionDirty, directionsPending: Boolean(directionDraft?.request),
    sourceDirty: Boolean(changes?.source),
    briefDirty: Boolean(changes?.brief),
    urlDirty: Boolean(urlDraft.trim()),
    updateDrafts, save, start, bindAnalysis, reload, checkStatus, requestDirections, selectDirection, saveDirection, retrySave,
    keepLocalDraft, useServerSource, adoptLocalVersion,
    setUrlDraft, validImportDraft, startUrlImport, stopUrlWaiting, checkUrlStatus, retryUrlImport, confirmUrlSource,
    setUrlPreviewDraft,
  };
}
