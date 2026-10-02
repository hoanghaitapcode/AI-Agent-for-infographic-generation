import type { DocumentSpec } from "../types";

export class DocumentAPIError extends Error {
  readonly status: number;
  readonly code: string;
  readonly currentRevision?: number;

  constructor(status: number, code: string, message: string, currentRevision?: number) {
    super(message);
    this.name = "DocumentAPIError";
    this.status = status;
    this.code = code;
    this.currentRevision = currentRevision;
  }
}

export interface DocumentAPI {
  load(projectId: string, signal: AbortSignal): Promise<DocumentSpec>;
  save(projectId: string, spec: DocumentSpec, signal: AbortSignal): Promise<DocumentSpec>;
}

const messages: Record<string, string> = {
  unauthenticated: "Phiên đăng nhập không còn hợp lệ. Hãy đăng nhập lại; bản nháp vẫn được giữ ở trang này.",
  not_found: "Không tìm thấy tài liệu hoặc bạn không có quyền truy cập.",
  revision_conflict: "Tài liệu đã thay đổi ở phiên khác. Bản nháp của bạn vẫn được giữ.",
  invalid_document: "Tài liệu không hợp lệ hoặc chứa thay đổi ở phần đang khóa. Hãy kiểm tra lại.",
  payload_too_large: "Tài liệu vượt quá giới hạn 1 MiB.",
};

const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

export function readDocument(value: unknown): DocumentSpec {
  // Server validates the complete JSON Schema. Check the response envelope and
  // persistence identity before replacing a local draft.
  if (!record(value) || value.schemaVersion !== 1 || typeof value.documentId !== "string" ||
      !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value.documentId) ||
      !Number.isInteger(value.revision) || (value.revision as number) < 1 ||
      (value.revision as number) > 2147483647 || !record(value.canvas) ||
      !record(value.theme) || !Array.isArray(value.elements)) {
    throw new DocumentAPIError(0, "invalid_response", "API trả về tài liệu không hợp lệ. Bản nháp chưa bị thay thế.");
  }
  return value as DocumentSpec;
}

// TV1 can inject the shared authenticated fetch implementation here. Cookies
// use the same-origin Next rewrite; bearer/CSRF headers belong to that client.
export function createDocumentAPI(request: typeof fetch = (...args) => fetch(...args)): DocumentAPI {
  async function send(projectId: string, signal: AbortSignal, spec?: DocumentSpec) {
    const response = await request(`/api/v1/projects/${encodeURIComponent(projectId)}/document`, {
      method: spec ? "PUT" : "GET",
      credentials: "same-origin",
      cache: "no-store",
      signal,
      ...(spec ? {
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ baseRevision: spec.revision, spec }),
      } : {}),
    });
    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) {
      const error = record(body) && record(body.error) ? body.error : {};
      const code = typeof error.code === "string" ? error.code : "request_failed";
      const revision = typeof error.currentRevision === "number" && Number.isInteger(error.currentRevision)
        ? error.currentRevision : undefined;
      throw new DocumentAPIError(response.status, code, messages[code] ?? "Không thể hoàn tất yêu cầu. Bản nháp vẫn được giữ; bạn có thể thử lại.", revision);
    }
    return readDocument(body);
  }
  return {
    load: (id, signal) => send(id, signal),
    save: (id, spec, signal) => send(id, signal, spec),
  };
}

export const documentAPI = createDocumentAPI();
