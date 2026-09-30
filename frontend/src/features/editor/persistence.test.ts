import { describe, expect, it, vi } from "vitest";
import { DocumentAPIError } from "./api/documents";
import { DocumentPersistence } from "./persistence";
import { deferred, fixture, titled } from "./tests/fixture";
import type { DocumentSpec } from "./types";

function setup() {
  const api = {
    load: vi.fn(async () => fixture()),
    save: vi.fn(async (_id: string, spec: DocumentSpec) => ({ ...spec, revision: spec.revision + 1 })),
  };
  return { api, store: new DocumentPersistence("project-1", api) };
}

describe("document persistence", () => {
  it("keeps one draft, sends loaded revision and waits for save acknowledgement", async () => {
    const { store, api } = setup();
    await store.load();
    expect(store.snapshot()).toMatchObject({ dirty: false, savedRevision: 1, phase: "ready" });
    expect(await store.save()).toBe(false);
    const draft = titled(fixture(), "Tiêu đề đã sửa");
    store.updateDraft(draft);
    const pending = deferred<DocumentSpec>();
    api.save.mockReturnValueOnce(pending.promise);
    const save = store.save();
    expect(store.snapshot()).toMatchObject({ dirty: true, phase: "saving", savedRevision: 1 });
    expect(store.updateDraft(titled(draft, "Late edit"))).toBe(false);
    expect(await store.save()).toBe(false);
    expect(await store.load(true)).toBe(false);
    expect(api.save).toHaveBeenCalledTimes(1);
    expect(api.save.mock.calls[0][1].revision).toBe(1);
    pending.resolve({ ...draft, revision: 2 });
    expect(await save).toBe(true);
    expect(store.snapshot()).toMatchObject({ dirty: false, phase: "ready", savedRevision: 2, draft: { revision: 2 } });
  });

  it.each([
    new TypeError("Failed to fetch"),
    new DocumentAPIError(401, "unauthenticated", "Đăng nhập lại"),
    new DocumentAPIError(422, "invalid_document", "Không hợp lệ"),
    new DocumentAPIError(500, "internal_error", "Lỗi server"),
  ])("preserves draft and revision after %s", async (error) => {
    const { store, api } = setup();
    await store.load();
    const draft = titled(fixture(), "Bản nháp cần giữ");
    store.updateDraft(draft);
    api.save.mockRejectedValueOnce(error);
    expect(await store.save()).toBe(false);
    expect(store.snapshot()).toMatchObject({ phase: "error", dirty: true, savedRevision: 1, draft });
    expect(store.updateDraft(titled(draft, "Sửa tiếp"))).toBe(true);
  });

  it("preserves a conflicting draft without retrying, even after a failed reload", async () => {
    const { store, api } = setup();
    await store.load();
    const draft = titled(fixture(), "Tab B chưa lưu");
    store.updateDraft(draft);
    api.save.mockRejectedValueOnce(new DocumentAPIError(409, "revision_conflict", "Xung đột", 2));
    await store.save();
    expect(store.snapshot()).toMatchObject({ phase: "conflict", currentRevision: 2, draft, savedRevision: 1, dirty: true });
    expect(await store.save()).toBe(false);
    expect(await store.load()).toBe(false);
    api.load.mockRejectedValueOnce(new TypeError("offline"));
    expect(await store.load(true)).toBe(false);
    expect(store.snapshot()).toMatchObject({ draft, dirty: true, currentRevision: 2 });
    expect(await store.save()).toBe(false);
    api.load.mockResolvedValueOnce({ ...titled(fixture(), "Tab A đã lưu"), revision: 2 });
    expect(await store.load(true)).toBe(true);
    expect(store.snapshot()).toMatchObject({ phase: "ready", currentRevision: null, dirty: false, savedRevision: 2 });
    expect(api.save).toHaveBeenCalledTimes(1);
  });

  it.each([0, 1, 3])("rejects unexpected save response revision %d without losing edits", async (revision) => {
    const { store, api } = setup();
    await store.load();
    const draft = titled(fixture(), "Unsaved");
    store.updateDraft(draft);
    api.save.mockResolvedValueOnce({ ...draft, revision });
    expect(await store.save()).toBe(false);
    expect(store.snapshot()).toMatchObject({ phase: "error", draft, dirty: true, savedRevision: 1 });
  });

  it("rejects a successful response for another document", async () => {
    const { store, api } = setup();
    await store.load();
    store.updateDraft(titled(fixture(), "Unsaved"));
    api.save.mockResolvedValueOnce({ ...fixture(), revision: 2, documentId: "other" });
    expect(await store.save()).toBe(false);
    expect(store.snapshot().dirty).toBe(true);
  });

  it("ignores cancelled late responses and can load again after StrictMode cleanup", async () => {
    const { store, api } = setup();
    const pending = deferred<DocumentSpec>();
    api.load.mockReturnValueOnce(pending.promise);
    const oldLoad = store.load();
    store.cancelPending();
    api.load.mockResolvedValueOnce({ ...fixture(), revision: 3 });
    await store.load();
    pending.resolve(fixture());
    await oldLoad;
    expect(store.snapshot().savedRevision).toBe(3);
  });

  it("detects reverted edits, ignores object key order, and protects server identity", async () => {
    const { store } = setup();
    await store.load();
    store.updateDraft(titled(fixture(), "Changed"));
    const original = fixture();
    original.canvas = { backgroundColor: original.canvas.backgroundColor, height: original.canvas.height, width: original.canvas.width };
    original.revision = 99;
    original.documentId = "spoof";
    store.updateDraft(original);
    expect(store.snapshot()).toMatchObject({ dirty: false, savedRevision: 1, draft: { documentId: fixture().documentId, revision: 1 } });
    expect(Object.isFrozen(store.snapshot().draft?.elements[0])).toBe(true);
  });
});
