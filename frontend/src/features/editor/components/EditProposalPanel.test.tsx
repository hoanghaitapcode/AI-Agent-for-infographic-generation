import { renderWithI18n as render } from "@/i18n/testing";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { EditorHost } from "./EditorHost";
import { EditProposalPanel } from "./EditProposalPanel";
import { DocumentAPIError, type DocumentAPI } from "../api/documents";
import type { EditAPI, EditProposal } from "../api/edits";
import { fixture, deferred } from "../tests/fixture";
import type { DocumentSpec } from "../types";

afterEach(cleanup);

function proposal(): EditProposal {
  const spec = fixture();
  return { baseRevision: 1, targetId: "title-01", operations: [{ type: "replace_text", targetId: "title-01", text: "Mới" }],
    diff: { targetId: "title-01", field: "text", before: spec.elements[0].kind === "text" ? spec.elements[0].text : "", after: "Mới" }, providerSource: "mock" };
}

function harness(edits: EditAPI) {
  const documents: DocumentAPI = { load: async () => fixture(), save: vi.fn() };
  render(<EditorHost projectId="a" api={documents} renderTools={(persistence, targetId) =>
    <EditProposalPanel key={targetId} projectId="a" targetId={targetId} persistence={persistence} api={edits} mock />} />);
  return documents;
}

async function preview() {
  await screen.findByText("Đã lưu · phiên bản 1");
  fireEvent.change(screen.getByLabelText("Yêu cầu chỉnh sửa"), { target: { value: "Đổi tiêu đề thành: Mới" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo đề xuất" }));
  await screen.findByRole("region", { name: "Xem trước thay đổi" });
}

it("preview and cancel do not change draft or call a writer; double Apply commits once", async () => {
  const pending = deferred<DocumentSpec>();
  const edits: EditAPI = { propose: vi.fn(async () => proposal()), apply: vi.fn(() => pending.promise) };
  const documents = harness(edits);
  await preview();
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", proposal().diff.before);
  fireEvent.click(screen.getByRole("button", { name: "Hủy đề xuất" }));
  expect(edits.apply).not.toHaveBeenCalled();
  expect(documents.save).not.toHaveBeenCalled();
  await preview();
  const button = screen.getByRole("button", { name: "Xác nhận áp dụng" });
  fireEvent.click(button); fireEvent.click(button);
  expect(edits.apply).toHaveBeenCalledTimes(1);
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("disabled", true);
  const saved = fixture(); saved.revision = 2;
  if (saved.elements[0].kind === "text") saved.elements[0].text = "Mới";
  pending.resolve(saved);
  await screen.findByText("Đã lưu · phiên bản 2");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Mới");
  expect(screen.queryByRole("region", { name: "Xem trước thay đổi" })).toBeNull();
});

it("keeps proposal and draft after conflict and does not auto retry", async () => {
  const edits: EditAPI = { propose: async () => proposal(), apply: vi.fn(async () => { throw new DocumentAPIError(409, "revision_conflict", "Đã thay đổi", 2); }) };
  harness(edits);
  await preview();
  fireEvent.click(screen.getByRole("button", { name: "Xác nhận áp dụng" }));
  await screen.findByText("Đã thay đổi");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", proposal().diff.before);
  expect(screen.getByRole("region", { name: "Xem trước thay đổi" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Xác nhận áp dụng" })).toHaveProperty("disabled", true);
  expect(edits.apply).toHaveBeenCalledTimes(1);
});

it("blocks applying preview over a dirty draft", async () => {
  const edits: EditAPI = { propose: async () => proposal(), apply: vi.fn() };
  harness(edits);
  await preview();
  fireEvent.change(screen.getByLabelText("Tiêu đề"), { target: { value: "Sửa tay" } });
  expect(screen.getByRole("button", { name: "Xác nhận áp dụng" })).toHaveProperty("disabled", true);
  expect(screen.getByRole("button", { name: "Tạo đề xuất" })).toHaveProperty("disabled", true);
  expect(edits.apply).not.toHaveBeenCalled();
});

it("ignores a cancelled proposal response even when transport ignores abort", async () => {
  const pending = deferred<EditProposal>();
  harness({ propose: () => pending.promise, apply: vi.fn() });
  await screen.findByText("Đã lưu · phiên bản 1");
  fireEvent.change(screen.getByLabelText("Yêu cầu chỉnh sửa"), { target: { value: "Đổi tiêu đề" } });
  fireEvent.click(screen.getByRole("button", { name: "Tạo đề xuất" }));
  fireEvent.click(screen.getByRole("button", { name: "Hủy đề xuất" }));
  pending.resolve(proposal());
  await waitFor(() => expect(screen.queryByRole("region", { name: "Xem trước thay đổi" })).toBeNull());
});

it("rejects an Apply response for the wrong document and keeps the proposal", async () => {
  const edits: EditAPI = { propose: async () => proposal(), apply: async () => ({ ...fixture(), documentId: "00000000-0000-0000-0000-000000000099", revision: 2 }) };
  harness(edits);
  await preview();
  fireEvent.click(screen.getByRole("button", { name: "Xác nhận áp dụng" }));
  await screen.findByRole("alert");
  expect(screen.getByRole("region", { name: "Xem trước thay đổi" })).toBeTruthy();
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", proposal().diff.before);
});
