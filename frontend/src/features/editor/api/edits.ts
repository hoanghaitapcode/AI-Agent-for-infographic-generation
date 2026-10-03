import { authenticatedFetch } from "./authenticated-fetch";
import { DocumentAPIError, readDocument } from "./documents";
import type { DocumentSpec } from "../types";

export type EditOperation = { type: "replace_text"; targetId: string; text: string };
export type EditRequest = { baseRevision: number; targetId: string; operations: [EditOperation] };
export type ProposalRequest = { baseRevision: number; targetId: string; instruction: string };
export type EditProposal = EditRequest & {
  diff: { targetId: string; field: "text"; before: string; after: string };
  providerSource: string;
};
export type EditAPI = {
  propose(projectId: string, input: ProposalRequest, signal: AbortSignal): Promise<EditProposal>;
  apply(projectId: string, input: EditRequest, signal: AbortSignal): Promise<DocumentSpec>;
};

const record = (value: unknown): value is Record<string, unknown> => value !== null && typeof value === "object" && !Array.isArray(value);
const messages: Record<string, string> = {
  revision_conflict: "Tài liệu đã thay đổi ở phiên khác. Đề xuất và bản nháp được giữ để đối chiếu.",
  unauthenticated: "Phiên đăng nhập hết hạn. Đăng nhập lại ở tab khác để giữ bản nháp.",
  clarification_required: "Hãy nói rõ nội dung cần đổi ở tiêu đề đã chọn. Chưa hỗ trợ đổi bố cục hoặc nhiều phần tử.",
  provider_unavailable: "Provider LLM thật đang chờ TV1 bàn giao.",
  provider_timeout: "Tạo đề xuất quá thời gian. Tài liệu chưa bị thay đổi.",
  invalid_provider_output: "Provider trả về đề xuất không hợp lệ. Tài liệu chưa bị thay đổi.",
};

export function createEditAPI(request: typeof fetch = authenticatedFetch): EditAPI {
  async function post(projectId: string, endpoint: string, input: unknown, signal: AbortSignal): Promise<unknown> {
    const response = await request(`/api/v1/projects/${encodeURIComponent(projectId)}/${endpoint}`, {
      method: "POST", credentials: "same-origin", cache: "no-store", signal,
      headers: { "Content-Type": "application/json" }, body: JSON.stringify(input),
    });
    const body: unknown = await response.json().catch(() => null);
    if (!response.ok) {
      const error = record(body) && record(body.error) ? body.error : {};
      const code = typeof error.code === "string" ? error.code : "request_failed";
      throw new DocumentAPIError(response.status, code, messages[code] ?? "Không thể hoàn tất yêu cầu. Đề xuất và bản nháp vẫn được giữ.",
        typeof error.currentRevision === "number" ? error.currentRevision : undefined);
    }
    return body;
  }
  return {
    propose: async (id, input, signal) => {
      const value = await post(id, "edit-proposals", input, signal);
      if (!record(value) || value.baseRevision !== input.baseRevision || value.targetId !== input.targetId ||
          !Array.isArray(value.operations) || value.operations.length !== 1 || !record(value.operations[0]) ||
          value.operations[0].type !== "replace_text" || value.operations[0].targetId !== input.targetId ||
          typeof value.operations[0].text !== "string" || Array.from(value.operations[0].text).length > 5000 ||
          !record(value.diff) || value.diff.targetId !== input.targetId || value.diff.field !== "text" ||
          typeof value.diff.before !== "string" || value.diff.after !== value.operations[0].text || typeof value.providerSource !== "string") {
        throw new DocumentAPIError(0, "invalid_response", "Đề xuất không khớp revision, target hoặc diff.");
      }
      return value as EditProposal;
    },
    apply: async (id, input, signal) => readDocument(await post(id, "edit-operations", input, signal)),
  };
}

export const editAPI = createEditAPI();
