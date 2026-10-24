export type AssetResponse = {
  assetId: string;
  projectId: string;
  url: string;
  mimeType: string;
  sizeBytes: number;
  createdAt: string;
};

export type GenerateJobRequest = {
  targetId: string;
  baseRevision: number;
  prompt: string;
  idempotencyKey?: string;
};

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
};

export type JobStatusResponse = {
  jobId: string;
  status: "queued" | "running" | "succeeded" | "failed" | "cancelled";
  projectId: string;
  targetId: string;
  baseRevision: number;
  providerMode?: "mock" | "real";
  resultAssetId?: string;
  assetUrl?: string;
  error?: string;
  errorCode?: string;
  retryable?: boolean;
  executionPhase?: string;
  createdAt: string;
  updatedAt: string;
  artifactId?: string;
  errorCode?: string;
  retryable?: boolean;
  idempotencyKey?: string;
};

export type CapabilitiesResponse = {
  providerMode: "mock" | "real" | "unavailable";
  imageGeneration: {
    available: boolean;
    providerMode: "mock" | "real" | "unavailable";
  };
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
  idempotency_conflict: "Yêu cầu sinh ảnh trùng idempotencyKey nhưng khác thông tin gửi.",
  not_found: "Không tìm thấy dự án hoặc phần tử mục tiêu.",
  payload_too_large: "File hoặc nội dung tải lên vượt quá giới hạn dung lượng cho phép.",
  invalid_media_type: "Định dạng file không được hỗ trợ (chỉ chấp nhận PNG và JPEG).",
  invalid_image: "Dữ liệu hình ảnh bị hỏng hoặc không đúng định dạng chuẩn.",
  image_dimensions_exceeded: "Kích thước hình ảnh vượt quá giới hạn tối đa cho phép (8192px hoặc 16M pixel).",
  dependency_unavailable: "Hệ thống xử lý ảnh đang bận, vui lòng thử lại sau.",
  provider_unavailable: "Hệ thống sinh ảnh tạm thời không khả dụng.",
  missing_file: "Thiếu file trong yêu cầu tải lên.",
  invalid_request: "Thông tin yêu cầu không hợp lệ.",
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
      const message = typeof errObj.message === "string" ? errObj.message : (defaultMessages[code] ?? "Không thể upload file.");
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
      const message = typeof errObj.message === "string" ? errObj.message : (defaultMessages[code] ?? "Không thể khởi tạo job sinh ảnh.");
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
      const message = typeof errObj.message === "string" ? errObj.message : (defaultMessages[code] ?? "Không thể kiểm tra trạng thái job.");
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
          : defaultMessages[code] ?? "Không thể tối ưu prompt bằng AI.";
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
      const message = typeof errObj.message === "string" ? errObj.message : "Không thể lấy thông tin capabilities.";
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

