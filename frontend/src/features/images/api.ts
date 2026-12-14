import { apiClient } from "@/lib/api/client";
import type { DocumentSpec } from "@/features/editor/types";

import type { ImageBilling, ImageProvider } from "@/features/image-billing/model";

export type AssetResponse = {
  assetId: string;
  projectId: string;
  url: string;
  mimeType: string;
  sizeBytes: number;
  createdAt: string;
};

export type LayoutSelection = { layoutId?: string; variantId?: string };

export type GenerateJobRequest = LayoutSelection & {
  targetId: string;
  baseRevision: number;
  prompt: string;
  idempotencyKey?: string;
  size?: string;
  quality?: string;
  imageBilling?: ImageBilling;
};

export type ImageEditSource =
  | { sourceAssetId: string; sourceVersionId?: never }
  | { sourceVersionId: string; sourceAssetId?: never };

export type EditImageRequest = ImageEditSource & LayoutSelection & { prompt: string; idempotencyKey: string; imageBilling?: ImageBilling };

export type ImageEditJob = LayoutSelection & {
  kind: "edit_image";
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
  return apiClient<ImageEditJob>(`${artifactPath(projectId, artifactId)}/images/edit`, {
    method: "POST", body: JSON.stringify(request), signal,
  });
}

export function getLatestImageEdit(projectId: string, artifactId: string, signal: AbortSignal) {
  return apiClient<{ job: ImageEditJob | null }>(`${artifactPath(projectId, artifactId)}/jobs/latest?kind=edit_image`, {
    signal, cache: "no-store",
  });
}

export function getImageEditStatus(jobId: string, signal: AbortSignal) {
  return apiClient<ImageEditJob>(`/api/v1/jobs/${encodeURIComponent(jobId)}`, { signal, cache: "no-store" });
}

export type JobResponse = {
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

export type JobStatusResponse = {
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

export type ImageVersion = {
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

export function listImageVersions(projectId: string, artifactId: string, before: number | null, signal: AbortSignal) {
  const query = new URLSearchParams({ limit: "20" });
  if (before !== null) query.set("before", String(before));
  return apiClient<ImageVersionPage>(`${imageVersionsPath(projectId, artifactId)}?${query}`, { signal, timeoutMs: 15000, cache: "no-store" });
}

export function applyImageVersion(projectId: string, artifactId: string, versionId: string, targetId: string, baseRevision: number, signal: AbortSignal) {
  return apiClient<DocumentSpec>(`${imageVersionsPath(projectId, artifactId)}/${encodeURIComponent(versionId)}/apply`, {
    method: "POST",
    body: JSON.stringify({ targetId, baseRevision }),
    signal,
  });
}

export type ImageLayout = ImageVariant & { variants?: ImageVariant[] };
export type ImageVariant = { id: string; vi: string; en: string; instruction: string };

export type CapabilitiesResponse = {
  providerMode: "mock" | "real" | "unavailable";
  imageGeneration: {
    available: boolean;
    byokProviders?: ImageProvider[];
    layouts?: ImageLayout[];
    providerMode: "mock" | "real" | "unavailable";
  };
  imageEdit?: { available: boolean; byokProviders?: ImageProvider[] };
};

export class ImageAPIError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ImageAPIError";
    this.status = status;
    this.code = code;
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

const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

export function createImageAPI(request: typeof fetch = (...args) => fetch(...args)) {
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

    const response = await request("/api/v1/assets/upload", {
      method: "POST",
      credentials: "same-origin",
      body: formData,
      signal,
    });

    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) {
      const errObj = record(body) && record(body.error) ? body.error : {};
      const code = typeof errObj.code === "string" ? errObj.code : "upload_failed";
      const message = typeof errObj.message === "string" ? errObj.message : (defaultMessages[code] ?? "Upload failed.");
      throw new ImageAPIError(response.status, code, message);
    }

    return body as AssetResponse;
  }

  async function generateImage(
    projectId: string,
    req: GenerateJobRequest,
    signal?: AbortSignal
  ): Promise<JobResponse> {
    const response = await request(`/api/v1/projects/${encodeURIComponent(projectId)}/images/generate`, {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
      signal,
    });

    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) {
      const errObj = record(body) && record(body.error) ? body.error : {};
      const code = typeof errObj.code === "string" ? errObj.code : "generate_failed";
      const message = typeof errObj.message === "string" ? errObj.message : (defaultMessages[code] ?? "Could not start the generation job.");
      throw new ImageAPIError(response.status, code, message);
    }

    return body as JobResponse;
  }

  async function getJobStatus(jobId: string, signal?: AbortSignal): Promise<JobStatusResponse> {
    const response = await request(`/api/v1/jobs/${encodeURIComponent(jobId)}`, {
      method: "GET",
      credentials: "same-origin",
      cache: "no-store",
      signal,
    });

    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) {
      const errObj = record(body) && record(body.error) ? body.error : {};
      const code = typeof errObj.code === "string" ? errObj.code : "job_status_failed";
      const message = typeof errObj.message === "string" ? errObj.message : (defaultMessages[code] ?? "Could not check the job status.");
      throw new ImageAPIError(response.status, code, message);
    }

    return body as JobStatusResponse;
  }

  async function enhancePrompt(
    projectId: string,
    prompt: string,
    signal?: AbortSignal
  ): Promise<EnhancePromptResponse> {
    const response = await request(
      `/api/v1/projects/${encodeURIComponent(projectId)}/images/enhance-prompt`,
      {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ prompt }),
        signal,
      }
    );

    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) {
      const errObj = record(body) && record(body.error) ? body.error : {};
      const code = typeof errObj.code === "string" ? errObj.code : "enhance_failed";
      const message =
        typeof errObj.message === "string"
          ? errObj.message
          : defaultMessages[code] ?? "Prompt enhancement failed.";
      throw new ImageAPIError(response.status, code, message);
    }

    return body as EnhancePromptResponse;
  }

  async function getCapabilities(signal?: AbortSignal): Promise<CapabilitiesResponse> {
    const response = await request("/api/v1/capabilities", {
      method: "GET",
      credentials: "same-origin",
      cache: "no-store",
      signal,
    });

    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) {
      const errObj = record(body) && record(body.error) ? body.error : {};
      const code = typeof errObj.code === "string" ? errObj.code : "capabilities_failed";
      const message = typeof errObj.message === "string" ? errObj.message : "Could not load capabilities.";
      throw new ImageAPIError(response.status, code, message);
    }

    return body as CapabilitiesResponse;
  }

  return { uploadAsset, generateImage, getJobStatus, enhancePrompt, getCapabilities };
}

export type EnhancePromptResponse = {
  originalPrompt: string;
  enhancedPrompt: string;
};

export const imageAPI = createImageAPI();
