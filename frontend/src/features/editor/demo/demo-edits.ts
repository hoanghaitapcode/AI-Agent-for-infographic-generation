import { DocumentAPIError, type DocumentAPI } from "../api/documents";
import type { EditAPI } from "../api/edits";

export function createDemoEditAPI(documents: DocumentAPI): EditAPI {
  return {
    propose: async (id, request, signal) => {
      const doc = await documents.load(id, signal);
      if (doc.revision !== request.baseRevision) throw new DocumentAPIError(409, "revision_conflict", "Tài liệu đã thay đổi. Hãy đối chiếu bản mới.", doc.revision);
      const target = doc.elements.find((element) => element.id === request.targetId);
      if (!target || target.kind !== "text" || target.locks.content) throw new DocumentAPIError(422, "invalid_document", "Chọn text chưa khóa.");
      const prefix = "Đổi tiêu đề thành:";
      if (!request.instruction.trim().startsWith(prefix)) throw new DocumentAPIError(422, "clarification_required", "Mock chỉ hỗ trợ: Đổi tiêu đề thành: <nội dung>.");
      const text = request.instruction.trim().slice(prefix.length).trim();
      if (Array.from(text).length > 5000 || text.includes("\0")) throw new DocumentAPIError(422, "invalid_document", "Text không hợp lệ.");
      return { baseRevision: request.baseRevision, targetId: request.targetId,
        operations: [{ type: "replace_text", targetId: request.targetId, text }],
        diff: { targetId: request.targetId, field: "text", before: target.text, after: text }, providerSource: "mock" };
    },
    apply: async (id, request, signal) => {
      const doc = await documents.load(id, signal);
      if (doc.revision !== request.baseRevision) throw new DocumentAPIError(409, "revision_conflict", "Tài liệu đã thay đổi ở phiên khác. Đề xuất và bản nháp vẫn được giữ.", doc.revision);
      const op = request.operations[0];
      const target = doc.elements.find((element) => element.id === request.targetId);
      if (request.operations.length !== 1 || op.type !== "replace_text" || op.targetId !== request.targetId ||
          !target || target.kind !== "text" || target.locks.content || Array.from(op.text).length > 5000 || op.text.includes("\0")) {
        throw new DocumentAPIError(422, "invalid_document", "Operation sai scope hoặc text đang khóa.");
      }
      const next = { ...doc, elements: doc.elements.map((element) => element.id === target.id && element.kind === "text" ? { ...element, text: op.text } : element) };
      return documents.save(id, next, signal);
    },
  };
}
