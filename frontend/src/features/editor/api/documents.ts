import type { DocumentSpec } from "../types";
import { APIError, createJsonRequest } from "@/lib/api/client";

export class DocumentAPIError extends APIError {
  constructor(status: number, code: string, message: string, currentRevision?: number) {
    super(status, code, message, { currentRevision });
    this.name = "DocumentAPIError";
  }
}

export interface DocumentAPI {
  load(projectId: string, signal: AbortSignal): Promise<DocumentSpec>;
  save(projectId: string, spec: DocumentSpec, signal: AbortSignal): Promise<DocumentSpec>;
}

const messages: Record<string, string> = {
  unauthenticated: "Your session is no longer valid. Sign in again; your draft stays on this page.",
  not_found: "Document not found, or you do not have access.",
  revision_conflict: "The document changed in another session. Your draft is preserved.",
  invalid_document: "The document is invalid or contains locked-section changes. Review it again.",
  payload_too_large: "The document exceeds the 1 MiB limit.",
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

export function createDocumentAPI(fetchImpl?: typeof fetch): DocumentAPI {
  const request = createJsonRequest(fetchImpl);
  async function send(projectId: string, signal: AbortSignal, spec?: DocumentSpec) {
    try {
      const body = await request(`/api/v1/projects/${encodeURIComponent(projectId)}/document`, {
        method: spec ? "PUT" : "GET",
        body: spec ? { baseRevision: spec.revision, spec } : undefined,
        signal,
      }, value => value);
      return readDocument(body);
    } catch (error) {
      signal.throwIfAborted();
      if (!(error instanceof APIError)) throw error;
      throw new DocumentAPIError(error.status, error.code,
        messages[error.code] ?? "Không thể hoàn tất yêu cầu. Bản nháp vẫn được giữ; bạn có thể thử lại.", error.currentRevision);
    }
  }
  return {
    load: (id, signal) => send(id, signal),
    save: (id, spec, signal) => send(id, signal, spec),
  };
}

export const documentAPI = createDocumentAPI();
