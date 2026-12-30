import { APIError, createJsonRequest, readJsonObject, requestJson } from "@/lib/api/client";
import type { TransportOptions } from "@/lib/api/transport";
import { readCapability, readCharge, type BillingCapability, type CreditCharge } from "@/features/billing/api";
import type { DocumentSpec } from "@/features/editor/types";
import { readDocument } from "@/features/editor/api/documents";

import type { ImageBilling, ImageProvider } from "@/features/image-billing/model";

export type AssetResponse = {
  assetId: string;
  projectId: string;
  url: string;
  mimeType: string;
  sizeBytes: number;
  createdAt: string;
};

export type VisualStyle = { id: string; vi: string; en: string; group: number; recommendedLayout: string };
export type LayoutSelection = { styleId?: string; layoutId?: string; variantId?: string };

export type GenerateOptions = {
  quoteToken?: string;
  size?: string;
  quality?: string;
  imageBilling?: ImageBilling;
  locale?: "vi" | "en";
  analysisId?: string;
  contentMode?: "quick" | "guided";
  contentVersion?: number;
};

export type GenerateJobRequest = LayoutSelection & GenerateOptions & {
  targetId: string;
  baseRevision: number;
  prompt: string;
  idempotencyKey?: string;
};

export type ImageEditSource =
  | { sourceAssetId: string; sourceVersionId?: never }
  | { sourceVersionId: string; sourceAssetId?: never };

export type RegionShape = "rectangle" | "square" | "circle" | "ellipse" | "freehand";
export type RegionPoint = { x: number; y: number };
export type EditRegion = {
  composition?: { mode: "references"; assetIds: string[]; regionNumbers?: number[] };
  additional?: EditRegion[];
  left: number; top: number; right: number; bottom: number;
  shape?: RegionShape;
  points?: RegionPoint[];
};

export type EditImageRequest = ImageEditSource & LayoutSelection & { region?: EditRegion; prompt: string; idempotencyKey: string; imageBilling?: ImageBilling; quoteToken?: string };

export type ImageEditJob = LayoutSelection & {
  creditCharge?: CreditCharge;
  kind: "edit_image";
  region?: EditRegion;
  jobId: string;
  projectId: string;
  artifactId: string;
  status: JobResponse["status"];
  idempotencyKey?: string;
  prompt?: string;
  sourceAssetId?: string;
  sourceVersionId?: string;
  resultAssetId?: string;
  versionId?: string;
  errorCode?: string;
};

function artifactPath(projectId: string, artifactId: string) {
  return `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts/${encodeURIComponent(artifactId)}`;
}

export function editImage(projectId: string, artifactId: string, request: EditImageRequest, signal: AbortSignal) {
  return requestJson(`${artifactPath(projectId, artifactId)}/images/edit`, {
    method: "POST", body: request, signal,
  }, readJob<ImageEditJob>);
}

export function getLatestImageEdit(projectId: string, artifactId: string, signal: AbortSignal) {
  return requestJson(`${artifactPath(projectId, artifactId)}/jobs/latest?kind=edit_image`, { signal }, value => {
    const { job } = readJsonObject(value);
    return { job: job === null ? null : readJob<ImageEditJob>(job) };
  });
}

export function getImageEditStatus(jobId: string, signal: AbortSignal) {
  return requestJson(`/api/v1/jobs/${encodeURIComponent(jobId)}`, { signal }, readJob<ImageEditJob>);
}

export type JobResponse = {
  creditCharge?: CreditCharge;
  jobId: string;
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  projectId: string;
  targetId: string;
  baseRevision: number;
  providerJobId?: string;
  artifactId?: string;
  providerMode?: "mock" | "real";
  errorCode?: string;
  retryable?: boolean;
  idempotencyKey?: string;
  resultAssetId?: string;
  versionId?: string;
};

export type ApprovedCopy = {
  contentVersion: number;
  title: string;
  sections: {heading?: string; textLabels?: string[]}[];
};

export type JobStatusResponse = {
  creditCharge?: CreditCharge;
  approvedCopy?: ApprovedCopy;
  compiledPrompt?: string;
  jobId: string;
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  projectId: string;
  targetId: string;
  baseRevision: number;
  providerMode?: "mock" | "real";
  resultAssetId?: string;
  versionId?: string;
  assetUrl?: string;
  error?: string;
  errorCode?: string;
  retryable?: boolean;
  executionPhase?: string;
  createdAt: string;
  updatedAt: string;
  artifactId?: string;
  idempotencyKey?: string;
};

type LatestGeneration = JobStatusResponse & LayoutSelection & {
  idempotencyKey: string; prompt: string; providerJobId?: string; size?: string; quality?: string; imageBilling?: unknown;
};

export function getLatestImageGeneration(projectId: string, artifactId: string, signal: AbortSignal) {
  return requestJson(`${artifactPath(projectId, artifactId)}/jobs/latest`, { signal }, value => {
    const { job } = readJsonObject(value);
    if (job === null) return { job: null };
    const latest = readJob<LatestGeneration>(job);
    if (typeof latest.idempotencyKey !== "string" || typeof latest.prompt !== "string" ||
        typeof latest.targetId !== "string" || !Number.isInteger(latest.baseRevision)) {
      throw new TypeError("Unexpected latest generation response.");
    }
    return { job: latest };
  });
}

export type ImageVersion = {
  jobId?: string;
  versionId: string;
  versionNumber: number;
  parentVersionId: string | null;
  operation: "generate" | "edit";
  assetId: string;
  assetUrl: string;
  createdAt: string;
};

type ImageVersionPage = { items: ImageVersion[]; nextBefore: number | null };

function imageVersionsPath(projectId: string, artifactId: string) {
  return `${artifactPath(projectId, artifactId)}/image-versions`;
}

export function listImageVersions(projectId: string, artifactId: string, before: number | null, signal: AbortSignal, limit = 20) {
  const query = new URLSearchParams({ limit: String(limit) });
  if (before !== null) query.set("before", String(before));
  return requestJson<ImageVersionPage>(`${imageVersionsPath(projectId, artifactId)}?${query}`, { signal, timeoutMs: 15000 }, value => {
    const { items, nextBefore } = readJsonObject(value);
    if (!Array.isArray(items) || (nextBefore !== null && typeof nextBefore !== "number")) {
      throw new TypeError("Unexpected image version collection.");
    }
    return { items: items.map(value => {
      const item = readJsonObject(value);
      if (typeof item.versionId !== "string" || typeof item.assetId !== "string" ||
          typeof item.assetUrl !== "string" || !Number.isInteger(item.versionNumber)) {
        throw new TypeError("Unexpected image version.");
      }
      return item as unknown as ImageVersion;
    }), nextBefore };
  });
}

export function applyImageVersion(projectId: string, artifactId: string, versionId: string, targetId: string, baseRevision: number, signal: AbortSignal): Promise<DocumentSpec> {
  return requestJson(`${imageVersionsPath(projectId, artifactId)}/${encodeURIComponent(versionId)}/apply`, {
    method: "POST", body: { targetId, baseRevision }, signal,
  }, readDocument);
}

export type ImageLayout = ImageVariant & { variants?: ImageVariant[] };
export type ImageVariant = { id: string; vi: string; en: string; instruction: string };

export type CapabilitiesResponse = {
  billing?: BillingCapability;
  providerMode: "mock" | "real" | "unavailable";
  imageGeneration: {
    available: boolean;
    byokProviders?: ImageProvider[];
    layouts?: ImageLayout[];
    styles?: VisualStyle[];
    providerMode: "mock" | "real" | "unavailable";
  };
  imageEdit?: { defaults?: { size: string; quality: string }; available: boolean; byokProviders?: ImageProvider[] };
};

export class ImageAPIError extends APIError {
  constructor(status: number, code: string, message: string) {
    super(status, code, message);
    this.name = "ImageAPIError";
  }
}

const defaultMessages: Record<string, string> = {
  idempotency_conflict: "Duplicate idempotencyKey with different request payload.",
  not_found: "Project or target element not found.",
  payload_too_large: "File or content exceeds the size limit.",
  invalid_media_type: "Unsupported file format (only PNG and JPEG are accepted).",
  invalid_image: "Corrupted image data or an unsupported format.",
  image_dimensions_exceeded: "Image dimensions exceed the maximum allowed size (8192px or 16M pixels).",
  dependency_unavailable: "Image processing is busy, please try again later.",
  provider_unavailable: "Image generation is temporarily unavailable.",
  missing_file: "Missing file in the upload request.",
  invalid_request: "Invalid request payload.",
};

const jobStatuses = new Set(["queued", "running", "succeeded", "failed", "cancelled"]);

function readJob<T extends JobResponse | JobStatusResponse | ImageEditJob>(value: unknown): T {
  const job = readJsonObject(value);
  if (typeof job.jobId !== "string" || !job.jobId || typeof job.projectId !== "string" ||
      typeof job.status !== "string" || !jobStatuses.has(job.status)) {
    throw new TypeError("Unexpected image job response.");
  }
  if (job.creditCharge != null) readCharge(job.creditCharge);
  return job as unknown as T;
}

export function createImageAPI(fetchImpl?: typeof fetch) {
  const request = createJsonRequest(fetchImpl);
  async function send<T>(
    path: string, options: TransportOptions, decode: (value: unknown) => T, fallbackCode: string, fallbackMessage: string,
  ): Promise<T> {
    try {
      return await request(path, options, decode);
    } catch (error) {
      options.signal?.throwIfAborted();
      if (!(error instanceof APIError)) throw error;
      const code = error.code === "request_failed" ? fallbackCode : error.code;
      throw new ImageAPIError(error.status, code, error.httpMessage ?? defaultMessages[code] ?? fallbackMessage);
    }
  }

  async function uploadAsset(
    projectId: string,
    file: File,
    prompt?: string,
    signal?: AbortSignal
  ): Promise<AssetResponse> {
    const formData = new FormData();
    formData.append("file", file);
    formData.append("projectId", projectId);
    if (prompt) {
      formData.append("prompt", prompt);
    }

    return send("/api/v1/assets/upload", { method: "POST", body: formData, signal }, value => {
      const asset = readJsonObject(value);
      if (typeof asset.assetId !== "string" || asset.projectId !== projectId) throw new TypeError("Unexpected upload response.");
      return asset as unknown as AssetResponse;
    }, "upload_failed", "Upload failed.");
  }

  async function generateImage(
    projectId: string,
    req: GenerateJobRequest,
    signal?: AbortSignal
  ): Promise<JobResponse> {
    return send(`/api/v1/projects/${encodeURIComponent(projectId)}/images/generate`, { method: "POST", body: req, signal },
      readJob<JobResponse>, "generate_failed", "Could not start the generation job.");
  }

  async function getJobStatus(jobId: string, signal?: AbortSignal): Promise<JobStatusResponse> {
    return send(`/api/v1/jobs/${encodeURIComponent(jobId)}`, { signal }, readJob<JobStatusResponse>,
      "job_status_failed", "Could not check the job status.");
  }

  async function enhancePrompt(
    projectId: string,
    prompt: string,
    signal?: AbortSignal
  ): Promise<EnhancePromptResponse> {
    return send(`/api/v1/projects/${encodeURIComponent(projectId)}/images/enhance-prompt`, { method: "POST", body: { prompt }, signal },
      value => {
        const { originalPrompt, enhancedPrompt } = readJsonObject(value);
        if (typeof originalPrompt !== "string" || typeof enhancedPrompt !== "string") throw new TypeError("Unexpected prompt response.");
        return { originalPrompt, enhancedPrompt };
      }, "enhance_failed", "Prompt enhancement failed.");
  }

  async function getCapabilities(signal?: AbortSignal): Promise<CapabilitiesResponse> {
    return send("/api/v1/capabilities", { signal }, value => {
      const data = readJsonObject(value);
      if (data.billing !== undefined) readCapability(data.billing);
      return data as CapabilitiesResponse;
    },
      "capabilities_failed", "Could not load capabilities.");
  }

  return { uploadAsset, generateImage, getJobStatus, enhancePrompt, getCapabilities };
}

export type EnhancePromptResponse = {
  originalPrompt: string;
  enhancedPrompt: string;
};

export const imageAPI = createImageAPI();
