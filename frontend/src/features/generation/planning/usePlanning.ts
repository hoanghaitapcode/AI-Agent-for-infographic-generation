import { useEffect, useMemo, useRef, useState } from "react";
import { getMe } from "@/features/auth/api";
import { analysisLogoutMarker, observeSessionChanges } from "@/features/auth/session-change";
import { APIError } from "@/lib/api/client";
import { createTimedRequest } from "@/lib/api/request";
import type { BatchCapability } from "./batch/api";
import { planningApi, type ContentInput, type OutlinePreview, type Analysis, type AnalysisRequest, type Brief, type BriefContent, type Direction, type DirectionRequest, type DirectionSet, type Job, type Outline, type OutlineDraftContent, type OutlineIssue, type OutlinePage, type OutlineSection, type Source, type Workspace, type WorkspaceRequest } from "./api";

export const defaultBrief: BriefContent = {
  goal: "summarize", audience: "Người đọc phổ thông", detail: "standard",
  contentLanguage: "vi", desiredPageCount: "auto", mustKeepNotes: [],
};

type SourceDraft = { title: string; text: string };
type BriefDraft = Omit<BriefContent, "mustKeepNotes"> & { notes: string };
type Drafts = { source: SourceDraft; brief: BriefDraft };
type Loaded = {
  workspace: Workspace; enabled: boolean; canAnalyse: boolean; source: Source | null;
  brief: Brief | null; active: Analysis | null; directions: DirectionSet | null;
  savedDirection: Direction | null; userId: string;
  // Absent when the backend has no generation batches (S4-07).
  batch: BatchCapability | null;
  activeOutline: Outline | null;
  outlineIssues: OutlineIssue[];
};
type Save =
  | { kind: "source"; body: SourceDraft & { parentSourceId: string | null; idempotencyKey: string } }
  | { kind: "brief"; body: { content: BriefContent; idempotencyKey: string } };
type PendingSave = { baseVersion: number; createdAt?: number; request?: Save; bind?: WorkspaceRequest };
type DirectionDraft = {
  analysisId: string; briefId: string; createdAt: number;
  request?: DirectionRequest; setId?: string; selectedId: string | null;
};
type OutlineDraftBackup = {
  draft?: OutlineDraftContent;
  parentOutlineId?: string | null;
  baseVersion?: number;
};
type Backup = {
  drafts?: Partial<Drafts>; attempt?: AnalysisRequest; save?: PendingSave;
  directions?: DirectionDraft; outline?: OutlineDraftBackup; logoutMarker?: string | null;
};
type Candidate = { analysis: Analysis; baseWorkspaceVersion: number };

function outlineInputs(loaded: Loaded | null) {
  if (!loaded?.active || !loaded.source || !loaded.brief) return null;
  const { workspace, active, source, brief } = loaded;
  const { analysisId, briefId, directionSetId, directionId } = workspace;
  if (active.id !== analysisId || active.sourceId !== source.id || source.id !== workspace.sourceId ||
    active.briefId !== brief.id || brief.id !== briefId) return null;
  const refs = { analysisId, briefId, baseWorkspaceVersion: workspace.version };
  if (directionSetId === null && directionId === null) return { ...refs, mode: "content-first" as const };
  if (directionSetId && directionId) return { ...refs, directionSetId, directionId };
  return null;
}

function matchesOutline(outline: Outline, id: string, workspace: Workspace) {
  return outline.id === id && outline.projectId === workspace.projectId && outline.artifactId === workspace.artifactId &&
    outline.sourceId === workspace.sourceId && outline.briefId === workspace.briefId && outline.analysisId === workspace.analysisId &&
    (outline.directionSetId ?? null) === workspace.directionSetId && (outline.directionId ?? null) === workspace.directionId;
}

function briefDraft(brief: BriefContent): BriefDraft {
  return {
    goal: brief.goal, audience: brief.audience, detail: brief.detail,
    contentLanguage: brief.contentLanguage, desiredPageCount: brief.desiredPageCount,
    notes: (brief.mustKeepNotes ?? []).join("\n"),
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
    set.analysisId === workspace.analysisId && set.briefId === workspace.briefId &&
    (set.catalogVersion === "s4-r1" || set.catalogVersion === "s4-r2") &&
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
    if (backup.drafts || backup.attempt || backup.save || backup.directions || backup.outline) sessionStorage.setItem(key, JSON.stringify(backup));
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

function draftContent(outline: Outline): OutlineDraftContent {
  const { schemaVersion, pagePlan, brief, sourceItems, pages, requiredUnitIds, omittedUnits, repetitions, acknowledgments } = outline;
  return { schemaVersion, pagePlan, brief, sourceItems, pages, requiredUnitIds, omittedUnits, repetitions, acknowledgments };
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
  const [outlineDraft, setOutlineDraft] = useState<OutlineDraftContent | null>(null);
  const [candidateOutline, setCandidateOutline] = useState<Outline | null>(null);
  const [outlineJobId, setOutlineJobId] = useState<string | null>(null);
  const [outlineWaiting, setOutlineWaiting] = useState(false);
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
  const [question, setQuestion] = useState("");
  const [proposal, setProposal] = useState<{
    outline: Outline;
    analysis: Analysis;
    isCurrent: () => boolean;
    accept: () => Promise<void>;
  } | null>(null);
  function discardProposal() { setProposal(null); }
  const attemptRef = useRef<{ signature: string; source: string; analyse: string; outline: string; bind: string } | null>(null);

  useEffect(() => {
    const epoch = ++scopeEpoch.current;
    const current = () => scopeEpoch.current === epoch;
    const invalidate = () => { if (current()) ++scopeEpoch.current; };
    const stopObserving = observeSessionChanges(loggedOut => {
      const previous = state.current;
      if (loggedOut && previous) saveBackup(storageKey(previous.userId, projectId, artifactId), {
        drafts: undefined, attempt: undefined, save: undefined, directions: undefined, outline: undefined,
      });
      ++scopeEpoch.current;
      setQuestion("");
      discardProposal();
      attemptRef.current = null;
      state.current = null;
      writing.current = false;
      setLoaded(null);
      setDrafts(savedDrafts(null, null));
      setJob(null);
      setCandidate(null);
      setOutlineDraft(null);
      setCandidateOutline(null);
      setOutlineJobId(null);
      setOutlineWaiting(false);
      setWaiting(false);
      setPendingAttempt(null);
      setPendingSave(null);
      setDirectionDraft(null);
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
        const backupOutline = backup.outline?.baseVersion === workspace.version ? backup.outline : null;
        const parentId = workspace.outlineId ?? backupOutline?.parentOutlineId;
        const [sourceResponse, briefResponse, activeResponse, outlineResponse] = await Promise.all([
          workspace.sourceId ? api.source(workspace.sourceId) : null,
          workspace.briefId ? api.brief(workspace.briefId) : null,
          workspace.analysisId ? api.analysis(workspace.analysisId) : null,
          parentId ? api.outline(parentId).catch(issue => {
            if (!workspace.outlineId && issue instanceof APIError && issue.status === 404) return null;
            throw issue;
          }) : null,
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
        const parent = outlineResponse?.outline;
        const restore = parent && parent.id === backupOutline?.parentOutlineId && matchesOutline(parent, parent.id, workspace) &&
          (workspace.outlineId || (parent.status === "draft" && !parent.parentOutlineId));
        const value: Loaded = {
          workspace, enabled, canAnalyse: enabled && response.articlePlanning?.textProviderMode !== "none", userId: owner, batch: response.generationBatch ?? null, source: sourceResponse?.source ?? null,
          brief: briefResponse?.brief ?? null, active: activeResponse?.analysis ?? null,
          directions: directionResponse?.directionSet ?? null,
          savedDirection: (savedDirectionResponse ?? directionResponse)?.directionSet.options.find(option =>
            workspace.directionId === option.id && Boolean(workspace.directionSetId)) ?? null,
          activeOutline: workspace.outlineId && parent ? parent : null,
          outlineIssues: workspace.outlineId || restore ? outlineResponse?.issues ?? [] : [],
        };
        const saved = savedDrafts(value.source, value.brief);
        const recoveredDrafts = { ...saved, ...backup.drafts };
        let savedOperation = backup.save ?? null;
        if (savedOperation?.bind && bindCommitted(workspace, savedOperation.bind)) {
          const field = savedOperation.request?.kind;
          if (field) Object.assign(recoveredDrafts, { [field]: saved[field] });
          savedOperation = null;
          saveBackup(key, { drafts: changedDrafts(recoveredDrafts, saved), save: undefined, attempt: undefined });
        } else if (mutationExpired(savedOperation?.createdAt) || (restoredDirection?.request && mutationExpired(restoredDirection.createdAt))) {
          setError("pending_expired");
        } else if (savedOperation && workspace.version !== savedOperation.baseVersion) {
          setError("workspace_conflict");
        }
        const attempt = backup.attempt && sameAttempt(backup.attempt, workspace) ? backup.attempt : null;
        state.current = value;
        setLoaded(value);
        setDrafts(recoveredDrafts);
        setPendingSave(savedOperation);
        if (restoredDirection && workspace.directionSetId === restoredDirection.setId &&
          workspace.directionId === restoredDirection.selectedId) {
          setDirectionDraft(null);
          saveBackup(key, { directions: undefined });
        } else {
          setDirectionDraft(restoredDirection);
          if (!restoredDirection) saveBackup(key, { directions: undefined });
        }
        setPendingAttempt(attempt);

        setCandidateOutline(restore && !workspace.outlineId ? parent : null);
        if (restore && backupOutline.draft) {
          setOutlineDraft(backupOutline.draft);
        } else if (value.activeOutline) {
          setOutlineDraft(draftContent(value.activeOutline));
        } else {
          setOutlineDraft(null);
        }
        if (backup.outline && !restore) saveBackup(key, { outline: undefined });
        if (workspace.sourceId && workspace.briefId) {
          try {
            const { items } = await api.jobs(attempt?.idempotencyKey);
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
      state.current = null;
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

  function applyBinding(next: Loaded) {
    // A changed source, brief, analysis or direction invalidates the previous outline.
    const bound = { ...next, activeOutline: null, outlineIssues: [] };
    state.current = bound;
    setLoaded(bound);
    setCandidateOutline(null);
    setOutlineDraft(null);
    setOutlineJobId(null);
  }

  function save(kind: Save["kind"], content?: BriefContent) {
    return mutate(async (context, current) => {
      if (!context.enabled) return;
      const key = storageKey(context.userId, projectId, artifactId);
      const request: Save = kind === "source"
        ? { kind, body: { ...drafts.source, parentSourceId: context.source?.id ?? null, idempotencyKey: crypto.randomUUID() } }
        : { kind, body: { content: content!, idempotencyKey: crypto.randomUUID() } };
      let operation = pendingSave ?? { request, baseVersion: context.workspace.version, createdAt: Date.now() };
      if (mutationExpired(operation.createdAt)) { setError("pending_expired"); return; }
      if (operation.baseVersion !== context.workspace.version) { setError("workspace_conflict"); return; }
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
      const { workspace } = await api.bind(operation.bind);
      if (!current()) return;
      const [sourceResult, briefResult] = await Promise.all([
        workspace.sourceId && source?.id !== workspace.sourceId ? api.source(workspace.sourceId) : null,
        workspace.briefId && brief?.id !== workspace.briefId ? api.brief(workspace.briefId) : null,
      ]);
      if (!current()) return;
      const next = {
        ...context, workspace, source: sourceResult?.source ?? source,
        brief: briefResult?.brief ?? brief, active: null, directions: null, savedDirection: null,
      };
      const reset = savedDrafts(next.source, next.brief);
      const nextDrafts = operation.request?.kind === "source"
        ? { ...drafts, source: reset.source }
        : { ...drafts, brief: reset.brief };
      applyBinding(next);
      setDrafts(nextDrafts);
      setPendingSave(null);
      setDirectionDraft(null);
      setPendingAttempt(null);
      setCandidate(null);
      setJob(null);
      setWaiting(false);
      setPollInterrupted(false);
      saveBackup(key, { drafts: changedDrafts(nextDrafts, reset), attempt: undefined, save: undefined, directions: undefined });
    });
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
      const found = checkOnly || pendingAttempt ? (await api.jobs(payload.idempotencyKey)).items[0] : undefined;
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
      applyBinding(next);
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
      applyBinding(next);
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

  function discardAndReload() {
    const current = state.current;
    if (current) saveBackup(storageKey(current.userId, projectId, artifactId), {outline:undefined});
    reload();
  }

  function reload() {
    discardProposal();
    const current = state.current;
    if (current) saveBackup(storageKey(current.userId, projectId, artifactId), {
      drafts: changedDrafts(drafts, savedDrafts(current.source, current.brief)), save: undefined, attempt: undefined,
      directions: directionDraft?.request && mutationExpired(directionDraft.createdAt)
        ? undefined : directionDraft ?? undefined,
    });
    setError(null);
    setJob(null);
    setOutlineJobId(null);
    setWaiting(false);
    setCandidate(null);
    setPendingSave(null);
    setPendingAttempt(null);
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

  const changes = changedDrafts(drafts, savedDrafts(loaded?.source ?? null, loaded?.brief ?? null));
  const selectedDirectionId = directionDraft ? directionDraft.selectedId : loaded?.workspace.directionId ?? null;
  const directionDirty = Boolean(loaded && selectedDirectionId && (loaded.directions?.id !== loaded.workspace.directionSetId ||
    selectedDirectionId !== loaded.workspace.directionId));

  function updateOutlineDraft(next: OutlineDraftContent) {
    discardProposal();
    if (next.pagePlan) next = {...next, pagePlan:{...next.pagePlan, pageCount:next.pages.length}};
    setOutlineDraft(next);
    const current = state.current;
    if (current) {
      saveBackup(storageKey(current.userId, projectId, artifactId), {
        outline: {
          draft: next,
          parentOutlineId: current.activeOutline?.id ?? candidateOutline?.id ?? null,
          baseVersion: current.workspace.version,
        },
      });
    }
  }

  function updatePageTitle(pageId: string, title: string) {
    if (!outlineDraft) return;
    const nextPages = outlineDraft.pages.map(p => p.id === pageId ? { ...p, title } : p);
    updateOutlineDraft({ ...outlineDraft, pages: nextPages });
  }

  function newLabel(structured: boolean): Partial<OutlineSection> {
    if (!structured) return {};
    return {origin:"user_edited", textLabels:[{id:"label-" + crypto.randomUUID().slice(0, 12), text:"", unitIds:[], preservedFactIds:[], origin:"user_edited"}]};
  }

  function addPage() {
    if (!outlineDraft || outlineDraft.pages.length >= 5) return;
    const newNum = outlineDraft.pages.length + 1;
    const newPage: OutlinePage = {
      id: `page-${crypto.randomUUID().slice(0, 8)}`,
      title: `Trang ${newNum}`,
      sections: [
        {
          id: `s-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`,
          heading: "",
          text: "",
          unitIds: [],
          preservedFactIds: [],
          origin: "user",
          ...newLabel(!!outlineDraft.pagePlan),
        },
      ],
    };
    updateOutlineDraft({ ...outlineDraft, pages: [...outlineDraft.pages, newPage] });
  }

  function removePage(pageId: string) {
    if (!outlineDraft || outlineDraft.pages.length <= 1) return;
    const nextPages = outlineDraft.pages.filter(p => p.id !== pageId);
    updateOutlineDraft({ ...outlineDraft, pages: nextPages });
  }

  function movePage(pageId: string, direction: "up" | "down") {
    if (!outlineDraft) return;
    const index = outlineDraft.pages.findIndex(p => p.id === pageId);
    if (index === -1) return;
    const targetIndex = direction === "up" ? index - 1 : index + 1;
    if (targetIndex < 0 || targetIndex >= outlineDraft.pages.length) return;
    const nextPages = [...outlineDraft.pages];
    const [removed] = nextPages.splice(index, 1);
    nextPages.splice(targetIndex, 0, removed);
    updateOutlineDraft({ ...outlineDraft, pages: nextPages });
  }

  function addSection(pageId: string) {
    if (!outlineDraft) return;
    const totalSections = outlineDraft.pages.reduce((acc, p) => acc + p.sections.length, 0);
    if (totalSections >= 30) return;
    const newSec: OutlineSection = {
      id: `s-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`,
      heading: "",
      text: "",
      unitIds: [],
      preservedFactIds: [],
      origin: "user",
      ...newLabel(!!outlineDraft.pagePlan),
    };
    const nextPages = outlineDraft.pages.map(p => p.id === pageId ? { ...p, sections: [...p.sections, newSec] } : p);
    updateOutlineDraft({ ...outlineDraft, pages: nextPages });
  }

  function removeSection(pageId: string, sectionId: string) {
    if (!outlineDraft) return;
    const nextPages = outlineDraft.pages.map(p => {
      if (p.id !== pageId) return p;
      return { ...p, sections: p.sections.filter(s => s.id !== sectionId) };
    });
    updateOutlineDraft({ ...outlineDraft, pages: nextPages });
  }

  function moveSection(fromPageId: string, sectionId: string, direction: "up" | "down" | string) {
    if (!outlineDraft) return;
    const fromPage = outlineDraft.pages.find(p => p.id === fromPageId);
    if (!fromPage) return;
    const secIndex = fromPage.sections.findIndex(s => s.id === sectionId);
    if (secIndex === -1) return;
    const section = fromPage.sections[secIndex];

    if (direction === "up" || direction === "down") {
      const targetIndex = direction === "up" ? secIndex - 1 : secIndex + 1;
      if (targetIndex < 0 || targetIndex >= fromPage.sections.length) return;
      const nextSections = [...fromPage.sections];
      nextSections.splice(secIndex, 1);
      nextSections.splice(targetIndex, 0, section);
      const nextPages = outlineDraft.pages.map(p => p.id === fromPageId ? { ...p, sections: nextSections } : p);
      updateOutlineDraft({ ...outlineDraft, pages: nextPages });
    } else {
      const targetPageId = direction;
      if (targetPageId === fromPageId) return;
      const nextPages = outlineDraft.pages.map(p => {
        if (p.id === fromPageId) {
          return { ...p, sections: p.sections.filter(s => s.id !== sectionId) };
        }
        if (p.id === targetPageId) {
          return { ...p, sections: [...p.sections, section] };
        }
        return p;
      });
      updateOutlineDraft({ ...outlineDraft, pages: nextPages });
    }
  }

  function updateSection(pageId: string, sectionId: string, patch: Partial<OutlineSection>) {
    if (!outlineDraft) return;
    const nextPages = outlineDraft.pages.map(p => {
      if (p.id !== pageId) return p;
      return {
        ...p,
        sections: p.sections.map(s => s.id === sectionId ? { ...s, ...patch } : s),
      };
    });
    updateOutlineDraft({ ...outlineDraft, pages: nextPages });
  }

  const supplement = useRef<{text:string; source:Source} | null>(null);
  async function preview(pageCount: number, text: string, selectedUnitIds: string[] = []) {
    let result: OutlinePreview | undefined;
    await mutate(async (context, current) => {
      const parent = context.activeOutline;
      if (!context.enabled || context !== loaded || !parent?.pagePlan || outlineDirty) return;
      let sourceId: string | undefined;
      if (text.trim()) {
        if (supplement.current?.text !== text) {
          const {source} = await api.createSource({title:"", text, parentSourceId:context.workspace.sourceId, idempotencyKey:crypto.randomUUID()});
          if (!current() || source.projectId !== projectId || source.artifactId !== artifactId) return;
          supplement.current = {text, source};
        }
        sourceId = supplement.current.source.id;
      }
      const response = await api.preview(parent.id, {pageCount, ...(sourceId && {sourceId, selectedUnitIds})});
      if (current() && context === state.current) result = response;
    });
    return result;
  }

  const draftWrite = useRef<{
    context: Loaded;
    content: OutlineDraftContent;
    key: string;
  } | null>(null);

  async function saveOutlineDraft(): Promise<boolean> {
    if (!outlineDraft || proposal || error === "workspace_conflict") return false;
    let succeeded = false;
    await mutate(async (context, current) => {
      if (context !== loaded) return;
      const parentId = context.activeOutline?.id ?? candidateOutline?.id ?? null;
      if (draftWrite.current?.context !== context || draftWrite.current.content !== outlineDraft) {
        draftWrite.current = {context, content:outlineDraft, key:crypto.randomUUID()};
      }
      const res = await api.saveOutlineDraft({
        parentOutlineId: parentId,
        content: {...outlineDraft, sourceItems:undefined},
        baseWorkspaceVersion: context.workspace.version,
        idempotencyKey: draftWrite.current.key,
      });
      if (!current()) return;
      draftWrite.current = null;
      if (res.workspace.version <= context.workspace.version || !res.workspace.outlineId ||
          !matchesOutline(res.outline, res.workspace.outlineId, res.workspace) ||
          res.workspace.projectId !== projectId || res.workspace.artifactId !== artifactId) {
        setError("workspace_conflict");
        return;
      }
      const nextLoaded: Loaded = {
        ...context,
        workspace: res.workspace,
        activeOutline: res.outline,
        outlineIssues: res.issues ?? [],
      };
      state.current = nextLoaded;
      setLoaded(nextLoaded);
      setCandidateOutline(null);
      setOutlineDraft(draftContent(res.outline));
      saveBackup(storageKey(context.userId, projectId, artifactId), {
        outline: undefined,
      });
      succeeded = true;
    });
    return succeeded;
  }

  const approvalWrite = useRef<{payload:string; key:string} | null>(null);

  async function approveOutline(acknowledgments: string[]): Promise<boolean> {
    const activeId = state.current?.activeOutline?.id;
    if (!activeId || outlineDirty || proposal || error === "workspace_conflict" ||
        state.current?.outlineIssues.some(issue => issue.severity === "error")) return false;
    let succeeded = false;
    await mutate(async (context, current) => {
      const outline = context.activeOutline;
      if (context !== loaded || !outline || outline.status !== "draft" ||
          context.workspace.outlineId !== activeId || !matchesOutline(outline, activeId, context.workspace)) {
        setError("workspace_conflict");
        return;
      }
      const body = {contentHash:outline.contentHash, baseWorkspaceVersion:context.workspace.version, acknowledgments};
      const payload = JSON.stringify([activeId, body]);
      if (approvalWrite.current?.payload !== payload) {
        approvalWrite.current = {payload, key:crypto.randomUUID()};
      }
      const res = await api.approveOutline(activeId, {
        ...body, idempotencyKey:approvalWrite.current.key,
      }).catch(issue => {
        if (requestRejected(issue)) approvalWrite.current = null;
        if (issue instanceof APIError && issue.status === 409 && issue.code !== "request_in_progress") {
          if (current()) setError("workspace_conflict");
          return null;
        }
        throw issue;
      });
      if (!current() || !res) return;
      approvalWrite.current = null;
      if (res.workspace.version <= context.workspace.version || res.workspace.outlineId !== activeId ||
          res.workspace.approvedOutlineId !== activeId || res.outline.status !== "approved" ||
          res.outline.contentHash !== outline.contentHash || !matchesOutline(res.outline, activeId, context.workspace) ||
          !matchesOutline(res.outline, activeId, res.workspace)) {
        setError("workspace_conflict");
        return;
      }
      const nextLoaded: Loaded = {
        ...context,
        workspace: res.workspace,
        activeOutline: res.outline,
        outlineIssues: res.issues ?? [],
      };
      state.current = nextLoaded;
      setLoaded(nextLoaded);
      setOutlineDraft(draftContent(res.outline));
      succeeded = true;
    });
    return succeeded;
  }

  const inputs = outlineInputs(loaded);

  async function pollResult(
    id: string,
    expected: { baseWorkspaceVersion: number } & (
      { kind: "analysis" } | { kind: "outline"; analysisId: string; briefId: string }
    ),
    current: () => boolean,
  ): Promise<string | undefined> {
    const deadline = Date.now() + 180_000;
    while (current() && Date.now() < deadline) {
      const { job } = await api.job(id);
      if (!current()) return;
      if (job.id !== id || job.kind !== expected.kind || job.projectId !== projectId ||
          job.artifactId !== artifactId || job.baseWorkspaceVersion !== expected.baseWorkspaceVersion ||
          (expected.kind === "outline" && (job.inputRefs.analysisId !== expected.analysisId ||
            job.inputRefs.briefId !== expected.briefId))) {
        setError("workspace_conflict");
        return;
      }
      if (job.status === "failed" || job.status === "cancelled") {
        if (expected.kind === "analysis") attemptRef.current = null;
        else { setOutlineJobId(null); if (attemptRef.current) attemptRef.current.outline = crypto.randomUUID(); }
        setError(job.error?.code ?? "failed");
        return;
      }
      if (job.status === "succeeded") {
        if (job.result?.resourceType !== expected.kind || !job.result.id) {
          setError("workspace_conflict");
          return;
        }
        return job.result.id;
      }
      await new Promise(resolve => setTimeout(resolve, 1500));
    }
    if (current()) setError("unconfirmed");
  }

  function analyse(
    changes: Omit<ContentInput, "sourceId" | "overrides" | "outputLanguage"> & Partial<Pick<ContentInput, "overrides" | "outputLanguage">>,
    text: string, isCurrent: () => boolean = () => true,
  ) {
    return mutate(async (context, inScope) => {
      const current = () => inScope() && isCurrent();
      if (!context.canAnalyse || context !== loaded || proposal || pendingSave || pendingAttempt || waiting) return;
      const previous = context.active?.contentInput;
      const briefSettings = context.brief;
      // Legacy briefs were entered manually. For evaluated briefs only carry
      // explicit overrides forward, leaving inferred fields free to change.
      const overrides = previous?.overrides ?? (briefSettings ? {
        audience: briefSettings.audience, goal: briefSettings.goal, detail: briefSettings.detail,
        contentLanguage: briefSettings.contentLanguage, desiredPageCount: briefSettings.desiredPageCount,
        mustKeepNotes: briefSettings.mustKeepNotes,
      } : {});
      const edited = outlineDraft?.brief;
      const original = context.active?.evaluation?.brief;
      const manual = edited && original ? {
        ...(edited.topic !== undefined && edited.topic !== context.active?.topic && {topic:edited.topic}),
        ...(edited.mainMessage !== undefined && edited.mainMessage !== context.active?.mainMessage && {mainMessage:edited.mainMessage}),
        ...(edited.audience !== original.audience && {audience:edited.audience}),
        ...(edited.goal !== original.goal && {goal:edited.goal}),
        ...(edited.contentLanguage !== original.contentLanguage && {contentLanguage:edited.contentLanguage}),
        ...(JSON.stringify(edited.mustKeepNotes) !== JSON.stringify(original.mustKeepNotes) && {mustKeepNotes:edited.mustKeepNotes}),
      } : {};
      const input = {
        ...changes, overrides:{...overrides, ...manual, ...changes.overrides},
        outputLanguage: changes.outputLanguage ?? manual.contentLanguage ?? previous?.outputLanguage ?? briefSettings?.contentLanguage ?? changes.locale,
      };
      setQuestion("");
      const baseWorkspaceVersion = context.workspace.version;
      const signature = JSON.stringify([context.userId, projectId, artifactId, baseWorkspaceVersion, input, text]);
      // Reuse mutation keys if a response was lost or polling was interrupted.
      if (attemptRef.current?.signature !== signature) {
        attemptRef.current = { signature, source: crypto.randomUUID(), analyse: crypto.randomUUID(), outline: crypto.randomUUID(), bind: crypto.randomUUID() };
      }
      const keys = attemptRef.current;
      const sourceId = !text.trim() ? null : context.source?.text === text ? context.source.id :
        (await api.createSource({title:"", text, parentSourceId:context.source?.id ?? null, idempotencyKey:keys.source})).source.id;
      if (!current()) return;
      const { job } = await api.analyse({...input, sourceId, baseWorkspaceVersion, idempotencyKey:keys.analyse});
      const resultId = await pollResult(job.id, { kind: "analysis", baseWorkspaceVersion }, current);
      if (!resultId || !current()) return;
      const {analysis} = await api.analysis(resultId);
      if (!current()) return;
      if (analysis.id !== resultId || analysis.projectId !== projectId || analysis.artifactId !== artifactId ||
          !analysis.evaluation || analysis.contentInput?.prompt !== input.prompt || analysis.contentInput.sourceId !== sourceId) {
        setError("workspace_conflict");
        return;
      }
      if (analysis.evaluation.decision === "clarify") {
        setQuestion(analysis.evaluation.reason);
        return;
      }
      const [{source}, {brief}] = await Promise.all([api.source(analysis.sourceId), api.brief(analysis.briefId)]);
      if (!current()) return;
      if (source.id !== analysis.sourceId || brief.id !== analysis.briefId ||
          [source, brief].some(record => record.projectId !== projectId || record.artifactId !== artifactId)) {
        setError("workspace_conflict");
        return;
      }
      const request = bindBody(context.workspace, {
        sourceId:source.id, briefId:brief.id, analysisId:analysis.id, idempotencyKey:keys.bind,
      });
      const next = {...context, source, brief, active:analysis, directions:null, savedDirection:null,
        workspace:{...context.workspace, ...request, outlineId:null, approvedOutlineId:null}};
      // Stage replacements against the saved version. Retrying the same input
      // replays the outline key after a timeout without publishing it early.
      const replacing = Boolean(outlineDraft || context.workspace.outlineId || context.workspace.approvedOutlineId);
      const staged = replacing ? await loadOutline(next, current, null, keys.outline) : undefined;
      if (!current()) return;
      async function publish(base: Loaded, valid: () => boolean) {
        if (base !== context || !isCurrent()) return;
        const {workspace} = await api.bind(request);
        if (!valid()) return;
        if (!bindCommitted(workspace, request) || workspace.projectId !== projectId || workspace.artifactId !== artifactId) {
          setError("workspace_conflict");
          return;
        }
        discardProposal();
        applyBinding({...next, workspace});
        setDrafts(savedDrafts(source, brief));
        setDirectionDraft(null);
        attemptRef.current = null;
        if (!state.current) return;
        if (staged) showOutline(state.current, staged);
        else await generateOutline(state.current, valid, null);
      }
      if (staged) setProposal({outline:staged.outline, analysis, isCurrent, accept:() => mutate(publish)});
      else if (!replacing) await publish(context, current);
    });
  }

  function startOutlineJob() {
    return mutate(async (context, current) => {
      if (context !== loaded) return;
      await generateOutline(context, current, outlineJobId);
    });
  }

  async function generateOutline(context: Loaded, current: () => boolean, resume: string | null) {
    const candidate = await loadOutline(context, current, resume);
    if (candidate && current()) showOutline(context, candidate);
  }

  async function loadOutline(context: Loaded, current: () => boolean, resume: string | null, stagedKey?: string) {
    const inputs = outlineInputs(context);
    if (!context.enabled || !inputs) return;
    const epoch = scopeEpoch.current;
    setOutlineWaiting(true);
    try {
      const id = resume ?? (await api.enqueueOutline({ ...inputs, idempotencyKey: stagedKey ?? crypto.randomUUID() })).job.id;
      if (!current()) return;
      if (!stagedKey) setOutlineJobId(id);
      const resultId = await pollResult(id, { ...inputs, kind: "outline" }, current);
      if (!resultId || !current()) return;
      const { outline, issues } = await api.outline(resultId);
      if (!current()) return;
      if (!matchesOutline(outline, resultId, context.workspace) || outline.status !== "draft") {
        setError("workspace_conflict");
        return;
      }
      setOutlineJobId(null);
      return {outline, issues};
    } finally {
      if (scopeEpoch.current === epoch) setOutlineWaiting(false);
    }
  }

  function showOutline(context: Loaded, {outline, issues}: Awaited<ReturnType<typeof api.outline>>) {
    setCandidateOutline(outline);
    const draft = draftContent(outline);
    setOutlineDraft(draft);
    saveBackup(storageKey(context.userId, projectId, artifactId), {
      outline: {draft, parentOutlineId:outline.id, baseVersion:context.workspace.version},
    });
    const next = { ...context, outlineIssues: issues ?? [] };
    state.current = next;
    setLoaded(next);
  }

  const outlineBaseline = loaded?.activeOutline ?? candidateOutline;
  const outlineDirty = Boolean(outlineDraft && outlineBaseline &&
    JSON.stringify(outlineDraft) !== JSON.stringify(draftContent(outlineBaseline)));

  return {
    preview, analyse, question, proposal, discardProposal, discardAndReload, loaded, drafts, candidate, job, pendingAttempt, pendingSave, waiting, busy, error, loading, pollInterrupted,
    selectedDirectionId, directionDirty, directionsPending: Boolean(directionDraft?.request),
    sourceDirty: Boolean(changes?.source),
    briefDirty: Boolean(changes?.brief),
    outlineDraft, candidateOutline, outlineWaiting, outlineDirty, outlineInterrupted: Boolean(outlineJobId && !outlineWaiting),
    hasOutlineInputs: Boolean(inputs), contentFirst: Boolean(inputs && "mode" in inputs),
    updateDrafts, save, start, bindAnalysis, reload, checkStatus, requestDirections, selectDirection, saveDirection, retrySave,
    startOutlineJob, updateOutlineDraft, updatePageTitle, addPage, removePage, movePage, addSection, removeSection, moveSection, updateSection,
    saveOutlineDraft, approveOutline,
  };
}
