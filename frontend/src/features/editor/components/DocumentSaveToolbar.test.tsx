import { StrictMode } from "react";
import { renderWithI18n as render } from "@/i18n/testing";
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { sessionIdentity } from "@/features/auth/session-identity";
import { DocumentAPIError, type DocumentAPI } from "../api/documents";
import { useDocumentPersistence } from "../hooks/useDocumentPersistence";
import { deferred, fixture, titled } from "../tests/fixture";
import type { DocumentSpec } from "../types";
import { DocumentSaveToolbar } from "./DocumentSaveToolbar";

afterEach(() => { cleanup(); sessionIdentity.invalidate(); });

// Test adapter for TV1's future canvas. It shares the same persistence state
// and respects readOnly, without introducing a fake editor/auth route in Next.
function Harness({ api, label = "Tiêu đề" }: { api: DocumentAPI; label?: string }) {
  const persistence = useDocumentPersistence("project-1", api);
  const text = persistence.draft?.elements.find((element) => element.kind === "text");
  return <div data-testid={label}>
    <input aria-label={label} disabled={persistence.readOnly} value={text?.kind === "text" ? text.text : ""}
      onChange={(event) => { if (persistence.draft) persistence.updateDraft(titled(persistence.draft, event.target.value)); }} />
    <DocumentSaveToolbar persistence={persistence} />
  </div>;
}

it("reloads an aborted initial Layers document once its owner is verified again", async () => {
  sessionIdentity.begin("owner");
  const first = deferred<DocumentSpec>();
  const load = vi.fn<DocumentAPI["load"]>()
    .mockReturnValueOnce(first.promise)
    .mockResolvedValueOnce({ ...titled(fixture(), "Đã tải lại"), revision: 2 });
  render(<Harness api={{ load, save: vi.fn() }} />);

  act(() => { sessionIdentity.invalidate(); });
  expect(load.mock.calls[0][1].aborted).toBe(true);
  expect(load).toHaveBeenCalledTimes(1);
  await act(async () => {
    sessionIdentity.verify("owner", sessionIdentity.getSnapshot().epoch);
    first.resolve(fixture());
  });
  expect(load).toHaveBeenCalledTimes(2);
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Đã tải lại");
});

it("keeps the owner's unsaved Layers draft after reverification", async () => {
  sessionIdentity.begin("owner");
  const load = vi.fn(async () => fixture());
  render(<Harness api={{ load, save: vi.fn() }} />);
  await screen.findByText("Đã lưu · phiên bản 1");
  fireEvent.change(screen.getByLabelText("Tiêu đề"), { target: { value: "Chưa lưu" } });

  act(() => {
    sessionIdentity.invalidate();
    sessionIdentity.verify("owner", sessionIdentity.getSnapshot().epoch);
  });
  expect(load).toHaveBeenCalledTimes(1);
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Chưa lưu");
  expect(screen.getByRole("button", { name: "Lưu" })).toHaveProperty("disabled", false);
});

it("locks editing while saving, shows confirmed revision, and reloads persisted content", async () => {
  let server = fixture();
  const pending = deferred<DocumentSpec>();
  const api: DocumentAPI = { load: vi.fn(async () => structuredClone(server)), save: vi.fn(() => pending.promise) };
  render(<StrictMode><Harness api={api} /></StrictMode>);
  await screen.findByText("Đã lưu · phiên bản 1");
  fireEvent.change(screen.getByLabelText("Tiêu đề"), { target: { value: "Nội dung mới" } });
  fireEvent.click(screen.getByRole("button", { name: "Lưu" }));
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("disabled", true);
  expect(screen.queryByText("Đã lưu · phiên bản 2")).toBeNull();
  server = { ...titled(fixture(), "Nội dung mới"), revision: 2 };
  pending.resolve(structuredClone(server));
  await screen.findByText("Đã lưu · phiên bản 2");
  expect(screen.getByRole("button", { name: "Lưu" })).toHaveProperty("disabled", true);
  cleanup();
  render(<Harness api={api} />);
  await screen.findByText("Đã lưu · phiên bản 2");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Nội dung mới");
});

it("keeps tab B draft on 409 and requires explicit discard before reload", async () => {
  let server = fixture();
  const api: DocumentAPI = {
    load: vi.fn(async () => structuredClone(server)),
    save: vi.fn(async (_id, spec) => {
      if (spec.revision !== server.revision) throw new DocumentAPIError(409, "revision_conflict", "Tài liệu đã thay đổi ở phiên khác.", server.revision);
      server = { ...structuredClone(spec), revision: server.revision + 1 };
      return structuredClone(server);
    }),
  };
  render(<><Harness api={api} label="Tab A" /><Harness api={api} label="Tab B" /></>);
  await waitFor(() => expect(screen.getAllByText("Đã lưu · phiên bản 1")).toHaveLength(2));
  const a = within(screen.getByTestId("Tab A"));
  const b = within(screen.getByTestId("Tab B"));
  fireEvent.change(a.getByLabelText("Tab A"), { target: { value: "A đã lưu" } });
  fireEvent.change(b.getByLabelText("Tab B"), { target: { value: "B chưa lưu" } });
  fireEvent.click(a.getByRole("button", { name: "Lưu" }));
  await a.findByText("Đã lưu · phiên bản 2");
  fireEvent.click(b.getByRole("button", { name: "Lưu" }));
  await b.findByRole("alert");
  expect(b.getByLabelText("Tab B")).toHaveProperty("value", "B chưa lưu");
  expect(b.getByRole("button", { name: "Lưu" })).toHaveProperty("disabled", true);
  expect(api.save).toHaveBeenCalledTimes(2);
  fireEvent.click(b.getByRole("button", { name: "Tải bản mới" }));
  fireEvent.click(b.getByRole("button", { name: "Giữ bản nháp" }));
  expect(b.getByLabelText("Tab B")).toHaveProperty("value", "B chưa lưu");
  fireEvent.click(b.getByRole("button", { name: "Tải bản mới" }));
  fireEvent.click(b.getByRole("button", { name: "Bỏ bản nháp và tải" }));
  await b.findByText("Đã lưu · phiên bản 2");
  expect(b.getByLabelText("Tab B")).toHaveProperty("value", "A đã lưu");
});

it("keeps the draft editable after a network error and warns before leaving", async () => {
  const api: DocumentAPI = { load: async () => fixture(), save: async () => { throw new TypeError("offline"); } };
  render(<Harness api={api} />);
  await screen.findByText("Đã lưu · phiên bản 1");
  fireEvent.change(screen.getByLabelText("Tiêu đề"), { target: { value: "Bản nháp offline" } });
  fireEvent.click(screen.getByRole("button", { name: "Lưu" }));
  await screen.findByRole("alert");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("value", "Bản nháp offline");
  expect(screen.getByLabelText("Tiêu đề")).toHaveProperty("disabled", false);
  const event = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(event);
  expect(event.defaultPrevented).toBe(true);
});
