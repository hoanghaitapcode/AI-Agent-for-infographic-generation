import { readJsonObject, requestJson } from "@/lib/api/client";
import type { HttpMethod } from "@/lib/api/transport";
import type { directionColors, directionStyles } from "./presets";
import type { BatchCapability } from "./batch/api";

type Scope = { projectId: string; artifactId: string };
type Snapshot = Scope & { id: string; createdAt: string };

export type Source = Snapshot & { title: string; text: string };
export type BriefContent = {
  goal: "summarize" | "communicate" | "guide";
  audience: string;
  detail: "concise" | "standard";
  contentLanguage: "vi";
  desiredPageCount: "auto" | 1 | 2 | 3 | 4 | 5;
  mustKeepNotes: string[];
};
export type Brief = Snapshot & BriefContent;
export type Evidence = { sourceId: string; start: number; end: number; quote: string };
export type ContentInput = {
  prompt: string;
  sourceId: string | null;
  sourceOnly: boolean;
  locale: "vi" | "en";
  outputLanguage: "vi" | "en";
  overrides: Partial<ResolvedBrief>;
};
export type Analysis = Snapshot & {
  contentInput?: ContentInput;
  evaluation?: {
    decision: "proceed" | "enrich" | "source-only" | "clarify";
    reason: string;
    origins: Record<"topic" | "mainMessage" | "goal" | "audience" | "contentLanguage", "override" | "prompt" | "inferred">;
    missingAspects: string[];
    brief: ResolvedBrief;
  };
  sourceId: string;
  briefId: string;
  topic: string;
  mainMessage: string;
  units: {
    id: string;
    text: string;
    kind: "fact" | "instruction" | "event" | "comparison" | "explanation";
    priority: "required" | "optional";
    mustKeepIndexes?: number[];
    evidence: Evidence[];
    facts: { id: string; literal: string; evidence: Evidence }[];
  }[];
  ambiguities: { id: string; message: string; unitIds: string[] }[];
  unmetMustKeepNotes: number[];
  provider: {
    mode: "real" | "mock";
    model: string;
    promptVersion: string;
    calls: number;
    inputTokens: number | null;
    outputTokens: number | null;
  };
};
export type Direction = {
  layoutId?: string;
  id: string;
  format: "list" | "process" | "timeline" | "comparison" | "statistics";
  style: typeof directionStyles[number];
  palette: keyof typeof directionColors;
  reason: string;
  supportingUnitIds: string[];
};
export type DirectionSet = Snapshot & {
  analysisId: string;
  briefId: string;
  catalogVersion: "s4-r1" | "s4-r2";
  options: Direction[];
  unavailable: { format: Direction["format"]; reason: string }[];
};
export type DirectionRequest = {
  analysisId: string;
  briefId: string;
  baseWorkspaceVersion: number;
  idempotencyKey: string;
};
export type Workspace = Scope & {
  version: number;
  sourceId: string | null;
  briefId: string | null;
  analysisId: string | null;
  directionSetId: string | null;
  directionId: string | null;
  outlineId: string | null;
  approvedOutlineId: string | null;
};
export type ResolvedBrief = Omit<BriefContent, "contentLanguage"> & {
  topic?: string;
  mainMessage?: string;
  contentLanguage: "vi" | "en";
};
type StructuredMetadata = {
  schemaVersion?: "structured-v2";
  brief?: ResolvedBrief;
  sourceItems?: PrintItem[];
  pagePlan?: { suggestedPageCount:number; pageCount:number; budget:number; textMode:"standard"|"minimal"|"none"; reason:string };
};
export type PrintItem = {
  id: string;
  text: string;
  origin: "source" | "ai_enriched" | "user_edited";
  unitIds: string[];
  preservedFactIds: string[];
  evidence?: Evidence[];
  aspect?: string;
};
export type OutlineSection = {
  textLabels?: PrintItem[];
  dialogues?: PrintItem[];
  visualDescription?: string;
  id: string;
  heading: string;
  text: string;
  unitIds: string[];
  preservedFactIds: string[];
  origin: PrintItem["origin"] | "user";
};

export type OutlinePage = {
  id: string;
  title: string;
  titleOrigin?: OutlineSection["origin"];
  sections: OutlineSection[];
};

export type Outline = Snapshot & StructuredMetadata & {
  status: "draft" | "approved";
  contentHashVersion?: "v2";
  contentHash: string;
  sourceId: string;
  briefId: string;
  analysisId: string;
  parentOutlineId?: string;
  directionSetId?: string;
  directionId?: string;
  style?: string;
  palette?: string;
  pages: OutlinePage[];
  requiredUnitIds: string[];
  omittedUnits: { unitId: string; reason: string }[];
  repetitions: { unitId: string; reason: string }[];
  acknowledgments: string[];
};

export type OutlineIssue = {
  code: string;
  message: string;
  severity: "warning" | "error";
  pageId?: string;
  sectionId?: string;
  unitId?: string;
};

type Supplement = { sourceId: string; selectedUnitIds: string[] };
export type OutlinePreview = { content: OutlineDraftContent; issues: OutlineIssue[] | null; suggestions: PrintItem[]; duplicates?: string[] };
export type OutlineDraftContent = StructuredMetadata & {
  supplement?: Supplement;
  pages: OutlinePage[];
  requiredUnitIds?: string[];
  omittedUnits?: { unitId: string; reason: string }[];
  repetitions?: { unitId: string; reason: string }[];
  acknowledgments?: string[];
};

export type SaveOutlineDraftRequest = {
  parentOutlineId: string | null;
  content: OutlineDraftContent;
  baseWorkspaceVersion: number;
  idempotencyKey: string;
};

export type ApproveOutlineRequest = {
  contentHash: string;
  baseWorkspaceVersion: number;
  acknowledgments: string[];
  idempotencyKey: string;
};

export type OutlineJobRequest = {
  analysisId: string;
  briefId: string;
  baseWorkspaceVersion: number;
  idempotencyKey: string;
} & (
  | { mode: "content-first"; directionSetId?: never; directionId?: never }
  | { mode?: never; directionSetId: string; directionId: string }
);

export type Job = Snapshot & {
  kind: "analysis" | "outline";
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  idempotencyKey: string;
  baseWorkspaceVersion: number;
  inputRefs: {
    sourceId?: string;
    briefId?: string;
    analysisId?: string;
    directionSetId?: string;
    directionId?: string;
  };
  result: { resourceType: "analysis" | "outline"; id: string } | null;
  error: { code: string; retryable: boolean } | null;
  providerMode: "real" | "mock";
};
export type AnalysisRequest = Job["inputRefs"] & { baseWorkspaceVersion: number; idempotencyKey: string };
export type WorkspaceRequest = Pick<Workspace, "sourceId" | "briefId" | "analysisId" | "directionSetId" | "directionId"> &
  { baseWorkspaceVersion: number; idempotencyKey: string };

export function planningApi({ projectId, artifactId }: Scope) {
  const prefix = `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts/${encodeURIComponent(artifactId)}/planning`;
  function request<T>(path: string, method: HttpMethod = "GET", body?: object): Promise<T> {
    return requestJson(prefix + path, { method, body, timeoutMs: method === "GET" ? 10_000 : 15_000 },
      value => readJsonObject(value) as T);
  }
  return {
    workspace: () => request<{
      workspace: Workspace;
      articlePlanning?: { enabled: boolean; schemaVersion: number; textProviderMode?: "none" | "mock" | "real" };
      generationBatch?: BatchCapability;
    }>("/workspace"),
    bind: (body: WorkspaceRequest) => request<{ workspace: Workspace }>("/workspace", "PUT", body),
    source: (id: string) => request<{ source: Source }>(`/sources/${encodeURIComponent(id)}`),
    createSource: (body: { title: string; text: string; parentSourceId: string | null; idempotencyKey: string }) =>
      request<{ source: Source }>("/sources", "POST", body),
    brief: (id: string) => request<{ brief: Brief }>(`/briefs/${encodeURIComponent(id)}`),
    createBrief: (body: { content: BriefContent; idempotencyKey: string }) => request<{ brief: Brief }>("/briefs", "POST", body),
    analyse: (body: ContentInput & {baseWorkspaceVersion: number; idempotencyKey: string}) =>
      request<{ job: Job }>("/content-analysis-jobs", "POST", body),
    enqueue: (body: AnalysisRequest) => request<{ job: Job }>("/analysis-jobs", "POST", body),
    jobs: (idempotencyKey?: string) => {
      const query = new URLSearchParams({ kind: "analysis", limit: idempotencyKey ? "1" : "20" });
      if (idempotencyKey) query.set("idempotencyKey", idempotencyKey);
      return request<{ items: Job[] }>(`/jobs?${query}`);
    },
    job: (id: string) => request<{ job: Job }>(`/jobs/${encodeURIComponent(id)}`),
    analysis: (id: string) => request<{ analysis: Analysis }>(`/analyses/${encodeURIComponent(id)}`),
    createDirections: (body: DirectionRequest) => request<{ directionSet: DirectionSet }>("/direction-sets", "POST", body),
    directions: (id: string) => request<{ directionSet: DirectionSet }>(`/direction-sets/${encodeURIComponent(id)}`),
    enqueueOutline: (body: OutlineJobRequest) => request<{ job: Job }>("/outline-jobs", "POST", body),
    outline: (id: string) => request<{ outline: Outline; issues: OutlineIssue[] | null }>(`/outlines/${encodeURIComponent(id)}`),
    suggestDesigns: (id: string, body: {contentHash:string; baseWorkspaceVersion:number; locale:"vi"|"en"; catalogVersion:string}) =>
      request<Record<string, unknown>>(`/outlines/${encodeURIComponent(id)}/suggest-designs`, "POST", body),
    preview: (id: string, body: Partial<Supplement> & {pageCount:number}) =>
      request<OutlinePreview>(`/outlines/${encodeURIComponent(id)}/preview`, "POST", body),
    saveOutlineDraft: (body: SaveOutlineDraftRequest) =>
      request<{ outline: Outline; workspace: Workspace; issues: OutlineIssue[] | null }>("/outline-drafts", "POST", body),
    approveOutline: (id: string, body: ApproveOutlineRequest) =>
      request<{ outline: Outline; workspace: Workspace; issues: OutlineIssue[] | null }>(`/outlines/${encodeURIComponent(id)}/approve`, "POST", body),
  };
}
