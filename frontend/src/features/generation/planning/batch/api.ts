import type { ImageBilling, ImageProvider } from "@/features/image-billing";
import { parseImageBilling } from "@/features/image-billing/payload";
import { readJsonObject, requestJson } from "@/lib/api/client";
import type { HttpMethod } from "@/lib/api/transport";

type Scope = { projectId: string; artifactId: string };

export type GuidedDesign = {layoutId: string; variantId?: string; styleId?: string};
export type GuidedSettings =
  | {aspectRatio: "1:1" | "2:3" | "3:2"; resolution: "1k"; quality: "low" | "medium" | "high"}
  | {aspectRatio: "2:3"; resolution: "auto"; quality: "auto"};
export type GuidedGeneration = {design: GuidedDesign; settings: GuidedSettings};
export type BatchCapability = {
  guidedEnabled?: boolean;
  styles?: import("@/features/images/api").VisualStyle[];
  enabled: boolean;
  /** Provider mode describes the platform only, not personal-key availability. */
  providerMode: "mock" | "real" | "unavailable";
  byokProviders?: ImageProvider[];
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
  design?: GuidedDesign;
  settings?: GuidedSettings;
  imageBilling?: ImageBilling;
  styleId?: string;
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
  providerMode?: "mock" | "real";
  design?: GuidedDesign;
  settings?: GuidedSettings;
  imageBilling?: ImageBilling;
  styleId?: string;
  approvedOutlineId: string;
  contentHash: string;
  baseWorkspaceVersion: number;
  idempotencyKey: string;
};
export type BatchAction = "pause" | "resume" | "retry_page" | "abandon";
export type BatchControlRequest = { action: BatchAction; pageId: string | null; idempotencyKey: string };
export type BatchApplyRequest = { baseRevision: number; idempotencyKey: string };
// The part of an approved outline that the start sheet needs.
export type ApprovedOutline = { id: string; status: string; contentHash: string; pages: { id: string; title: string }[] };

const batchStatuses = new Set(["running", "paused", "needs_attention", "completed", "abandoned"]);
const pageStates = new Set(["pending", "dispatching", "generating", "succeeded", "failed", "unknown", "cancelled"]);

function readBatchPage(value: unknown): BatchPage {
  const page = readJsonObject(value);
  const { pageId, index, title, outputArtifactId, targetId, attempt, maxAttempts, state, application, error } = page;
  if (typeof pageId !== "string" || !Number.isInteger(index) || typeof title !== "string" ||
      typeof outputArtifactId !== "string" || typeof targetId !== "string" ||
      !Number.isInteger(attempt) || !Number.isInteger(maxAttempts) ||
      typeof state !== "string" || !pageStates.has(state) || (application !== "none" && application !== "applied") ||
      (page.assetId !== null && typeof page.assetId !== "string")) {
    throw new TypeError("Unexpected generation batch page.");
  }
  if (error !== null) {
    const failure = readJsonObject(error);
    if (typeof failure.code !== "string" || typeof failure.message !== "string" || typeof failure.retryable !== "boolean") {
      throw new TypeError("Unexpected generation batch failure.");
    }
  }
  return page as BatchPage;
}

function readBatch(value: unknown, scope: Scope): GenerationBatch {
  const batch = readJsonObject(value);
  const { id, projectId, artifactId, approvedOutlineId, status, createdAt, updatedAt, providerMode, idempotencyKey, pages } = batch;
  if (projectId !== scope.projectId || artifactId !== scope.artifactId || typeof id !== "string" || !id ||
      typeof approvedOutlineId !== "string" || typeof idempotencyKey !== "string" ||
      typeof createdAt !== "string" || !Number.isFinite(Date.parse(createdAt)) ||
      typeof updatedAt !== "string" || !Number.isFinite(Date.parse(updatedAt)) ||
      typeof status !== "string" || !batchStatuses.has(status) ||
      (providerMode !== "mock" && providerMode !== "real") || !Array.isArray(pages)) {
    throw new TypeError("Unexpected generation batch response.");
  }
  if (batch.styleId !== undefined && typeof batch.styleId !== "string") throw new TypeError("Unexpected batch style.");
  const imageBilling = parseImageBilling(batch.imageBilling);
  if (batch.imageBilling !== undefined && !imageBilling) throw new TypeError("Unexpected batch billing source.");
  return { ...batch, imageBilling: imageBilling ?? undefined, pages: pages.map(readBatchPage) } as GenerationBatch;
}

function readOutline(value: unknown): { outline: ApprovedOutline } {
  const { id, status, contentHash, pages } = readJsonObject(readJsonObject(value).outline);
  if (typeof id !== "string" || typeof status !== "string" || typeof contentHash !== "string" || !Array.isArray(pages)) {
    throw new TypeError("Unexpected approved outline response.");
  }
  return { outline: { id, status, contentHash, pages: pages.map(value => {
    const { id, title } = readJsonObject(value);
    if (typeof id !== "string" || typeof title !== "string") throw new TypeError("Unexpected outline page.");
    return { id, title };
  }) } };
}

export function batchApi({ projectId, artifactId }: Scope) {
  const artifacts = `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts`;
  const planning = `${artifacts}/${encodeURIComponent(artifactId)}/planning`;
  const batches = `${planning}/generation-batches`;
  function request<T>(url: string, decode: (value: unknown) => T, method: HttpMethod = "GET", body?: object) {
    return requestJson(url, { method, body, timeoutMs: method === "GET" ? 10_000 : 20_000 }, decode);
  }
  function readOne(value: unknown) {
    return { batch: readBatch(readJsonObject(value).batch, { projectId, artifactId }) };
  }
  const one = (id: string) => `${batches}/${encodeURIComponent(id)}`;
  return {
    latest: () => request(`${batches}?limit=1`, value => {
      const { items } = readJsonObject(value);
      if (!Array.isArray(items)) throw new TypeError("Expected a batch collection.");
      return { items: items.map(item => readBatch(item, { projectId, artifactId })) };
    }),
    get: (id: string) => request(one(id), readOne),
    start: (body: StartRequest) => request(batches, value => {
      const response = readOne(value);
      const expected = body.imageBilling;
      if (body.design) {
        const { batch } = response;
        if (batch.idempotencyKey !== body.idempotencyKey || batch.approvedOutlineId !== body.approvedOutlineId ||
            (body.providerMode !== undefined && batch.providerMode !== body.providerMode) ||
            batch.contentHash !== body.contentHash || batch.baseWorkspaceVersion !== body.baseWorkspaceVersion ||
            batch.design?.layoutId !== body.design.layoutId || batch.design?.variantId !== body.design.variantId ||
            batch.design?.styleId !== body.design.styleId || batch.settings?.aspectRatio !== body.settings?.aspectRatio ||
            batch.settings?.resolution !== body.settings?.resolution || batch.settings?.quality !== body.settings?.quality) {
          throw new TypeError("Inconsistent guided generation response.");
        }
      }
      if ((body.design?.styleId ?? body.styleId) !== response.batch.styleId) throw new TypeError("Unexpected batch style.");
      const actual = response.batch.imageBilling;
      if (expected?.source === "user" ? actual?.source !== "user" ||
          actual.provider !== expected.provider || actual.credentialId !== expected.credentialId ||
          response.batch.idempotencyKey !== body.idempotencyKey : actual?.source === "user") {
        throw new TypeError("Inconsistent batch billing response.");
      }
      return response;
    }, "POST", body),
    control: (id: string, body: BatchControlRequest) => request(`${one(id)}/controls`, readOne, "POST", body),
    apply: (id: string, pageId: string, body: BatchApplyRequest) =>
      request(`${one(id)}/pages/${encodeURIComponent(pageId)}/apply`, readOne, "POST", body),
    approvedOutline: (id: string) => request(`${planning}/outlines/${encodeURIComponent(id)}`, readOutline),
    outputArtifact: (id: string) => request(`${artifacts}/${encodeURIComponent(id)}`, value => {
      const artifact = readJsonObject(readJsonObject(value).artifact);
      const { revision } = artifact;
      if (artifact.id !== id || typeof revision !== "number" || !Number.isInteger(revision) || revision < 1) {
        throw new TypeError("Unexpected output artifact response.");
      }
      return { artifact: { id, revision } };
    }),
  };
}

export const assetUrl = (assetId: string) => `/api/v1/assets/${encodeURIComponent(assetId)}`;
