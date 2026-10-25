import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { renderWithI18n as render } from "@/i18n/testing";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { VersionHistoryPanel } from "../components/VersionHistoryPanel";
import { versionCache } from "../cache";
import type { VersionAPI } from "../types";
import type { VersionListResponse } from "../types";
import type { DocumentSpec } from "../../editor/types";

beforeEach(() => versionCache.clear());
afterEach(cleanup);

it("R10-T02: two artifacts in the same project never reuse each other's history", async () => {
  const first: VersionAPI = { list: vi.fn(async () => ({ items: [{ revision: 8, createdAt: "2026-10-22T00:00:00Z" }], limit: 20, offset: 0 })), get: vi.fn(), restore: vi.fn() };
  const second: VersionAPI = { list: vi.fn(async () => ({ items: [{ revision: 3, createdAt: "2026-10-22T00:00:00Z" }], limit: 20, offset: 0 })), get: vi.fn(), restore: vi.fn() };
  const view = render(<VersionHistoryPanel projectId="project" userId="tester" artifactId="first" api={first} />);
  await screen.findByText("Phiên bản r8");
  view.rerender(<VersionHistoryPanel projectId="project" userId="tester" artifactId="second" api={second} />);
  await waitFor(() => expect(screen.queryByText("Phiên bản r8")).toBeNull());
  await screen.findByText("Phiên bản r3");
});

it("R10-T04: a late history response after session end never rehydrates the visible list", async () => {
  let resolve!: (value: VersionListResponse) => void;
  const api: VersionAPI = { list: vi.fn(() => new Promise<VersionListResponse>(done => { resolve = done; })), get: vi.fn(), restore: vi.fn() };
  render(<VersionHistoryPanel projectId="project" userId="tester" artifactId="first" sessionEpoch={versionCache.sessionEpoch} api={api} />);
  await waitFor(() => expect(api.list).toHaveBeenCalledTimes(1));
  act(() => versionCache.endSession());
  await act(async () => resolve({ items: [{ revision: 88, createdAt: "2026-10-22T00:00:00Z" }], limit: 20, offset: 0 }));
  expect(screen.queryByText("Phiên bản r88")).toBeNull();
});

it("R10-T05/T06: a committed revision refreshes visible history without turning a failed refresh into a failed commit", async () => {
  const api: VersionAPI = { list: vi.fn().mockResolvedValueOnce({ items: [{ revision: 1, createdAt: "2026-10-22T00:00:00Z" }], limit: 20, offset: 0 }).mockRejectedValueOnce(new Error("History temporarily unavailable")), get: vi.fn(), restore: vi.fn() };
  const scope = { userId: "tester", projectId: "project", artifactId: "first", sessionEpoch: versionCache.sessionEpoch };
  render(<VersionHistoryPanel {...scope} api={api} />);
  await screen.findByText("Phiên bản r1");
  act(() => versionCache.invalidateList(scope));
  // Uncoded failures surface a localized generic message, never the raw error text.
  await screen.findByText("Đã xảy ra lỗi không xác định. Vui lòng thử lại.");
  expect(api.restore).not.toHaveBeenCalled();
});

it("R10-T04: session end aborts pending history transport instead of leaving it until its deadline", async () => {
  let signal: AbortSignal | undefined;
  const api: VersionAPI = { list: vi.fn((_project, _options, nextSignal) => { signal = nextSignal; return new Promise<VersionListResponse>(() => {}); }), get: vi.fn(), restore: vi.fn() };
  render(<VersionHistoryPanel projectId="project" userId="tester" artifactId="first" sessionEpoch={versionCache.sessionEpoch} api={api} />);
  await waitFor(() => expect(signal).toBeDefined());
  act(() => versionCache.endSession());
  expect(signal!.aborted).toBe(true);
});

it("R10-T03: reopening a fresh cached list never extends its original freshness deadline", async () => {
  const clock = vi.spyOn(Date, "now").mockReturnValue(0);
  const api: VersionAPI = { list: vi.fn().mockResolvedValueOnce({ items: [{ revision: 1, createdAt: "2026-10-22T00:00:00Z" }], limit: 20, offset: 0 }).mockResolvedValueOnce({ items: [{ revision: 2, createdAt: "2026-10-22T00:00:00Z" }], limit: 20, offset: 0 }), get: vi.fn(), restore: vi.fn() };
  const props = { projectId: "project", userId: "tester", artifactId: "first", sessionEpoch: versionCache.sessionEpoch, api };
  const initial = render(<VersionHistoryPanel {...props} />);
  await screen.findByText("Phiên bản r1");
  initial.unmount();
  clock.mockReturnValue(29000);
  const reopened = render(<VersionHistoryPanel {...props} />);
  await screen.findByText("Phiên bản r1");
  expect(api.list).toHaveBeenCalledTimes(1);
  reopened.unmount();
  clock.mockReturnValue(31000);
  render(<VersionHistoryPanel {...props} />);
  await screen.findByText("Phiên bản r2");
  clock.mockRestore();
});

it("R10-T08: session ending at a restore commit notification prevents the old owner's success callback", async () => {
  const spec: DocumentSpec = { schemaVersion: 1, documentId: "doc", revision: 1, canvas: { width: 800, height: 600, backgroundColor: "#ffffff" }, theme: { fontFamily: "Inter", primaryColor: "#000000" }, elements: [] };
  const api: VersionAPI = { list: vi.fn(async () => ({ items: [{ revision: 1, createdAt: "2026-10-22T00:00:00Z" }], limit: 20, offset: 0 })), get: vi.fn(async () => spec), restore: vi.fn(async () => ({ ...spec, revision: 2 })) };
  const success = vi.fn();
  render(<VersionHistoryPanel projectId="project" userId="tester" artifactId="first" sessionEpoch={versionCache.sessionEpoch} api={api} onRestoreSuccess={success} />);
  await screen.findByText("Phiên bản r1");
  fireEvent.click(screen.getByRole("button", { name: "Xem trước phiên bản r1" }));
  fireEvent.click(await screen.findByRole("button", { name: "Khôi phục bản này (r1)" }));
  const unsubscribe = versionCache.subscribeInvalidation(() => versionCache.endSession());
  try {
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận thay thế bản nháp" }));
    await waitFor(() => expect(api.restore).toHaveBeenCalledTimes(1));
    await act(async () => {});
    expect(success).not.toHaveBeenCalled();
  } finally { unsubscribe(); }
});
