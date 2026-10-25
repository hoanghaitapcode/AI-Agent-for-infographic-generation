import { renderWithI18n as render } from "@/i18n/testing";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { EditorHost } from "./EditorHost";
import { DocumentAPIError, type DocumentAPI } from "../api/documents";
import { deferred, fixture } from "../tests/fixture";
import type { DocumentSpec } from "../types";

afterEach(cleanup);

it("renders the canvas, edits only selected text and freezes controls during a save", async () => {
  const pending = deferred<DocumentSpec>();
  const api: DocumentAPI = { load: async () => fixture(), save: vi.fn(() => pending.promise) };
  render(<EditorHost projectId="a" api={api} />);
  await screen.findByText("Đã lưu · phiên bản 1");
  expect(screen.getByRole("group", { name: "Bản xem trước infographic" })).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Tiêu đề"), { target: { value: "Mới" } });
  fireEvent.click(screen.getByRole("button", { name: "Lưu" }));
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("disabled", true);
  const submitted = vi.mocked(api.save).mock.calls[0][1];
  const expected = fixture();
  expected.elements[0] = { ...expected.elements[0], text: "Mới" } as typeof expected.elements[0];
  expect(submitted).toEqual(expected);
  pending.resolve({ ...expected, revision: 2 });
  await screen.findByText("Đã lưu · phiên bản 2");
});

it("keeps draft on session expiry and does not navigate away; leaving requires confirmation", async () => {
  const api: DocumentAPI = { load: async () => fixture(), save: async () => { throw new DocumentAPIError(401, "unauthenticated", "Phiên hết hạn"); } };
  render(<EditorHost projectId="a" api={api} />);
  await screen.findByText("Đã lưu · phiên bản 1");
  fireEvent.change(screen.getByLabelText("Tiêu đề"), { target: { value: "Giữ lại" } });
  fireEvent.click(screen.getByRole("button", { name: "Lưu" }));
  await screen.findByRole("region", { name: "Khôi phục phiên" });
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Giữ lại");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("disabled", false);
  fireEvent.click(screen.getByRole("link", { name: "Về dự án" }));
  await screen.findByRole("alertdialog", { name: "Rời editor" });
  fireEvent.click(screen.getByRole("button", { name: "Ở lại chỉnh sửa" }));
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Giữ lại");
});

it("retains draft if confirmed reload fails and respects locked content", async () => {
  let calls = 0;
  const spec = fixture();
  const api: DocumentAPI = { load: async () => { if (++calls > 1) throw new TypeError("offline"); return spec; }, save: vi.fn() };
  render(<EditorHost projectId="a" api={api} />);
  await screen.findByText("Đã lưu · phiên bản 1");
  fireEvent.change(screen.getByLabelText("Tiêu đề"), { target: { value: "Draft" } });
  fireEvent.click(screen.getByRole("button", { name: "Tải bản mới" }));
  fireEvent.click(screen.getByRole("button", { name: "Bỏ bản nháp và tải" }));
  await screen.findByRole("alert");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Draft");
  cleanup();
  spec.elements[0].locks.content = true;
  render(<EditorHost projectId="b" api={{ ...api, load: async () => spec }} />);
  await screen.findByText("Đã lưu · phiên bản 1");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("disabled", true);
});

it("ignores a late response from the previous project", async () => {
  const late = deferred<DocumentSpec>();
  const api: DocumentAPI = { load: async (id) => id === "a" ? late.promise : fixture(), save: vi.fn() };
  const { rerender } = render(<EditorHost projectId="a" api={api} />);
  rerender(<EditorHost projectId="b" api={api} />);
  await screen.findByText("Đã lưu · phiên bản 1");
  late.resolve({ ...fixture(), revision: 90 });
  await waitFor(() => expect(screen.queryByText("Đã lưu · phiên bản 90")).toBeNull());
});
