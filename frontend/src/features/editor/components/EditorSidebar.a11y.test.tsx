import { renderWithI18n as render } from "@/i18n/testing";
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, screen } from "@testing-library/react";
import { EditorSidebar } from "./EditorSidebar";
import type { VersionAPI } from "@/features/data-versions/types";
import { versionCache } from "@/features/data-versions/cache";
import { fixture, titled } from "../tests/fixture";
import type { DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import type { DocumentSpec } from "../types";

afterEach(() => {
  cleanup();
  versionCache.clear();
});

function harness(targetId: string | null = null) {
  const doc: DocumentSpec = { ...titled(fixture(), "Tab a11y"), revision: 1 };
  const versionAPI: VersionAPI = {
    list: vi.fn(async () => ({ items: [{ revision: 1, createdAt: "2026-10-22T10:00:00Z" }], limit: 20, offset: 0 })),
    get: vi.fn(async () => doc),
    restore: vi.fn(async () => doc),
  };

  // Minimal persistence surface consumed by the sidebar tabs.
  const snapshot = () => ({ draft: doc, savedRevision: 1, phase: "clean" as const, error: null, errorStatus: undefined, currentRevision: 1 });
  const persistence = {
    store: {
      snapshot,
      subscribe: () => () => {},
      subscribeCommit: () => () => {},
    },
    draft: doc,
    savedRevision: 1,
    dirty: false,
    error: null,
    errorStatus: undefined,
    currentRevision: 1,
    restore: vi.fn(async () => ({ ok: true as const, revision: 1 })),
    subscribeCommit: () => () => {},
  } as unknown as DocumentPersistenceControls;

  render(
    <EditorSidebar
      projectId="proj-tabs"
      userId="user-tabs"
      sessionEpoch={versionCache.getSessionEpoch()}
      targetId={targetId}
      persistence={persistence}
      clients={{ edit: {} as never, image: {} as never, version: versionAPI }}
    />
  );
  return { versionAPI };
}

it("R12-T06: exposes tablist/tab/tabpanel roles with translated names", async () => {
  harness();
  const tabs = screen.getAllByRole("tab");
  expect(tabs.map((tab) => tab.textContent)).toEqual(["✍️Văn bản AI", "🖼️Ảnh minh họa", "🕒Lịch sử & Xuất"]);
  const tablist = screen.getByRole("tablist");
  expect(tablist.getAttribute("aria-label")).toBe("Bảng điều khiển chỉnh sửa");
  const selected = tabs.filter((tab) => tab.getAttribute("aria-selected") === "true");
  expect(selected).toHaveLength(1);
  expect(selected[0].getAttribute("id")).toBe("editor-tab-text");
  const panel = screen.getByRole("tabpanel");
  expect(panel.getAttribute("aria-labelledby")).toBe("editor-tab-text");
});

it("R12-T06: roving tabindex keeps only the selected tab tabbable", () => {
  harness();
  const tabs = screen.getAllByRole("tab");
  expect(tabs[0].getAttribute("tabindex")).toBe("0");
  expect(tabs[1].getAttribute("tabindex")).toBe("-1");
  expect(tabs[2].getAttribute("tabindex")).toBe("-1");
});

it("R12-T06: Arrow/Home/End move selection and focus", () => {
  harness();
  const tabs = screen.getAllByRole("tab");
  tabs[0].focus();
  fireEvent.keyDown(tabs[0], { key: "ArrowRight" });
  expect(screen.getByRole("tab", { name: /Ảnh minh họa/ }).getAttribute("aria-selected")).toBe("true");
  expect(document.activeElement).toBe(screen.getByRole("tab", { name: /Ảnh minh họa/ }));

  fireEvent.keyDown(document.activeElement as HTMLElement, { key: "End" });
  expect(screen.getByRole("tab", { name: /Lịch sử & Xuất/ }).getAttribute("aria-selected")).toBe("true");
  expect(screen.getByRole("tabpanel").getAttribute("aria-labelledby")).toBe("editor-tab-history");

  fireEvent.keyDown(document.activeElement as HTMLElement, { key: "Home" });
  expect(screen.getByRole("tab", { name: /Văn bản AI/ }).getAttribute("aria-selected")).toBe("true");

  fireEvent.keyDown(document.activeElement as HTMLElement, { key: "ArrowUp" });
  expect(screen.getByRole("tab", { name: /Lịch sử & Xuất/ }).getAttribute("aria-selected")).toBe("true");
});

it("keeps the image tab selected automatically when an image element is selected", () => {
  const doc = titled(fixture(), "With image");
  const withImage: DocumentSpec = {
    ...doc,
    elements: [
      ...doc.elements,
      {
        id: "image-target",
        kind: "image",
        assetId: null,
        fit: "contain",
        altText: "",
        frame: { x: 0, y: 0, width: 100, height: 100 },
        locks: { position: false, size: false, content: false },
      },
    ],
  };
  const versionAPI: VersionAPI = { list: vi.fn(), get: vi.fn(), restore: vi.fn() };
  const snapshot = () => ({ draft: withImage, savedRevision: 1, phase: "clean" as const, error: null, errorStatus: undefined, currentRevision: 1 });
  const persistence = {
    store: { snapshot, subscribe: () => () => {}, subscribeCommit: () => () => {} },
    draft: withImage,
    savedRevision: 1,
    dirty: false,
    error: null,
    errorStatus: undefined,
    currentRevision: 1,
    restore: vi.fn(),
    subscribeCommit: () => () => {},
  } as unknown as DocumentPersistenceControls;
  render(
    <EditorSidebar
      projectId="proj-tabs"
      userId="user-tabs"
      sessionEpoch={versionCache.getSessionEpoch()}
      targetId="image-target"
      persistence={persistence}
      clients={{ edit: {} as never, image: {} as never, version: versionAPI }}
    />
  );
  expect(screen.getByRole("tab", { name: /Ảnh minh họa/ }).getAttribute("aria-selected")).toBe("true");
});
