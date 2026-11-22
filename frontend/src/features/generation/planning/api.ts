import { apiClient } from "@/lib/api/client";
import { createTimedRequest } from "@/lib/api/request";
import type { BatchCapability } from "./batch/api";

type Scope = { projectId: string; artifactId: string };
type Snapshot = Scope & { id: string; createdAt: string };

export type Source = Snapshot & {
  kind: string;
  title: string;
  text: string;
  /** SHA-256 of the exact UTF-8 bytes of `text`, computed by the server. */
  contentHash: string;
  parentSourceId: string | null;
  provenance: Record<string, unknown> | null;
};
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
export type Analysis = Snapshot & {
  sourceId: string;
  briefId: string;
  topic: string;
  mainMessage: string;
  units: {
    id: string;
    text: string;
    kind: "fact" | "instruction" | "event" | "comparison" | "explanation";
    priority: "required" | "optional";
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
  id: string;
  format: "list" | "process" | "timeline" | "comparison" | "statistics";
  style: "minimal" | "friendly" | "editorial";
  palette: "green" | "blue" | "warm" | "grayscale";
  reason: string;
  supportingUnitIds: string[];
};
export type DirectionSet = Snapshot & {
  analysisId: string;
  briefId: string;
  catalogVersion: "s4-r1";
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
export type Job = Snapshot & {
  kind: "analysis" | "url_import";
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  idempotencyKey: string;
  baseWorkspaceVersion: number;
  /** Present for url_import jobs; data only — never logged by the client. */
  submittedUrl?: string;
  inputRefs: { sourceId: string; briefId: string };
  result: { resourceType: "analysis" | "source"; id: string } | null;
  error: { code: string; retryable: boolean; details?: { issues?: string[] } } | null;
  providerMode: "real" | "mock" | "none";
};
export type AnalysisRequest = Job["inputRefs"] & { baseWorkspaceVersion: number; idempotencyKey: string };
export type UrlImportRequest = { url: string; baseWorkspaceVersion: number; idempotencyKey: string };
export type WorkspaceRequest = Pick<Workspace, "sourceId" | "briefId" | "analysisId" | "directionSetId" | "directionId"> &
  { baseWorkspaceVersion: number; idempotencyKey: string };

/**
 * Guards a createSource response before it is bound: same scope, expected
 * shape, and — when Web Crypto is available — the server hash recomputed over
 * the exact UTF-8 bytes of the returned text (AC02, shared with the backend).
 */
export async function verifySourceResponse(source: Source, scope: Scope): Promise<void> {
  if (source.projectId !== scope.projectId || source.artifactId !== scope.artifactId) throw new Error("scope");
  if (typeof source.id !== "string" || typeof source.createdAt !== "string" ||
    typeof source.title !== "string" || typeof source.text !== "string" ||
    typeof source.contentHash !== "string" || !/^[0-9a-f]{64}$/.test(source.contentHash)) throw new Error("shape");
  if (!globalThis.crypto?.subtle) return;
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(source.text));
  const hash = Array.from(new Uint8Array(digest)).map(byte => byte.toString(16).padStart(2, "0")).join("");
  if (hash !== source.contentHash) throw new Error("hash");
}

export function planningApi({ projectId, artifactId }: Scope) {
  const prefix = `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts/${encodeURIComponent(artifactId)}/planning`;
  async function request<T>(path: string, method = "GET", body?: object): Promise<T> {
    const timed = createTimedRequest(method === "GET" ? 10_000 : 15_000);
    try {
      const value = await apiClient<T>(prefix + path, {
        cache: "no-store", method, signal: timed.signal,
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      timed.signal.throwIfAborted();
      return value;
    } finally {
      timed.finish();
    }
  }
  return {
    workspace: () => request<{
      workspace: Workspace;
      articlePlanning?: { enabled: boolean; schemaVersion: number };
      generationBatch?: BatchCapability;
    }>("/workspace"),
    bind: (body: WorkspaceRequest) => request<{ workspace: Workspace }>("/workspace", "PUT", body),
    source: (id: string) => request<{ source: Source }>(`/sources/${encodeURIComponent(id)}`),
    createSource: (body: { title: string; text: string; parentSourceId: string | null; idempotencyKey: string }) =>
      request<{ source: Source }>("/sources", "POST", body),
    brief: (id: string) => request<{ brief: Brief }>(`/briefs/${encodeURIComponent(id)}`),
    createBrief: (body: { content: BriefContent; idempotencyKey: string }) => request<{ brief: Brief }>("/briefs", "POST", body),
    enqueue: (body: AnalysisRequest) => request<{ job: Job }>("/analysis-jobs", "POST", body),
    urlImport: (body: UrlImportRequest) => request<{ job: Job }>("/url-import-jobs", "POST", body),
    jobs: (kind: Job["kind"] = "analysis", idempotencyKey?: string) => {
      const query = new URLSearchParams({ kind, limit: idempotencyKey ? "1" : "20" });
      if (idempotencyKey) query.set("idempotencyKey", idempotencyKey);
      return request<{ items: Job[] }>(`/jobs?${query}`);
    },
    job: (id: string) => request<{ job: Job }>(`/jobs/${encodeURIComponent(id)}`),
    analysis: (id: string) => request<{ analysis: Analysis }>(`/analyses/${encodeURIComponent(id)}`),
    createDirections: (body: DirectionRequest) => request<{ directionSet: DirectionSet }>("/direction-sets", "POST", body),
    directions: (id: string) => request<{ directionSet: DirectionSet }>(`/direction-sets/${encodeURIComponent(id)}`),
  };
}
