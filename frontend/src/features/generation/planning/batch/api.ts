import { apiClient } from "@/lib/api/client";
import { createTimedRequest } from "@/lib/api/request";

type Scope = { projectId: string; artifactId: string };

export type BatchCapability = {
  enabled: boolean;
  providerMode: "mock" | "real" | "unavailable";
  maxPages: number;
  compilerVersion: string;
};
export type BatchStatus = "running" | "paused" | "needs_attention" | "completed" | "abandoned";
export type BatchPageState = "pending" | "dispatching" | "generating" | "succeeded" | "failed" | "unknown" | "cancelled";
export type BatchPage = {
  pageId: string;
  index: number;
  title: string;
  outputArtifactId: string;
  targetId: string;
  baseRevision: number;
  prompt: string;
  promptHash: string;
  attempt: number;
  maxAttempts: number;
  idempotencyKey: string | null;
  imageJobId: string | null;
  assetId: string | null;
  state: BatchPageState;
  error: { code: string; message: string; retryable: boolean } | null;
  application: "none" | "applied";
  appliedRevision: number | null;
};
export type GenerationBatch = Scope & {
  id: string;
  approvedOutlineId: string;
  contentHash: string;
  baseWorkspaceVersion: number;
  compilerVersion: string;
  providerMode: "mock" | "real";
  status: BatchStatus;
  idempotencyKey: string;
  createdAt: string;
  updatedAt: string;
  pages: BatchPage[];
};
export type StartRequest = {
  approvedOutlineId: string;
  contentHash: string;
  baseWorkspaceVersion: number;
  idempotencyKey: string;
};
export type BatchAction = "pause" | "resume" | "retry_page" | "abandon";
// The part of an approved outline that the start sheet needs.
export type ApprovedOutline = { id: string; status: string; contentHash: string; pages: { id: string; title: string }[] };

export function batchApi({ projectId, artifactId }: Scope) {
  const artifacts = `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts`;
  const planning = `${artifacts}/${encodeURIComponent(artifactId)}/planning`;
  const batches = `${planning}/generation-batches`;
  async function request<T>(url: string, method = "GET", body?: object): Promise<T> {
    const timed = createTimedRequest(method === "GET" ? 10_000 : 20_000);
    try {
      const value = await apiClient<T>(url, {
        cache: "no-store", method, signal: timed.signal,
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      timed.signal.throwIfAborted();
      return value;
    } finally {
      timed.finish();
    }
  }
  const one = (id: string) => `${batches}/${encodeURIComponent(id)}`;
  return {
    latest: () => request<{ items: GenerationBatch[] }>(`${batches}?limit=1`),
    get: (id: string) => request<{ batch: GenerationBatch }>(one(id)),
    start: (body: StartRequest) => request<{ batch: GenerationBatch }>(batches, "POST", body),
    control: (id: string, body: { action: BatchAction; pageId: string | null; idempotencyKey: string }) =>
      request<{ batch: GenerationBatch }>(`${one(id)}/controls`, "POST", body),
    apply: (id: string, pageId: string, body: { baseRevision: number; idempotencyKey: string }) =>
      request<{ batch: GenerationBatch }>(`${one(id)}/pages/${encodeURIComponent(pageId)}/apply`, "POST", body),
    approvedOutline: (id: string) => request<{ outline: ApprovedOutline }>(`${planning}/outlines/${encodeURIComponent(id)}`),
    outputArtifact: (id: string) => request<{ artifact: { id: string; revision: number } }>(`${artifacts}/${encodeURIComponent(id)}`),
  };
}

export const assetUrl = (assetId: string) => `/api/v1/assets/${encodeURIComponent(assetId)}`;
