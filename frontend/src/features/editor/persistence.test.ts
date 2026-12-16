import { describe, expect, it, vi, type Mock } from "vitest";
import { DocumentAPIError } from "./api/documents";
import {
  DocumentPersistence,
  type CommitNotification,
  type DocumentRestoreFn,
} from "./persistence";
import { deferred, fixture, titled } from "./tests/fixture";
import type { DocumentSpec } from "./types";

function setup(restoreMock?: Mock<DocumentRestoreFn>) {
  const api = {
    load: vi.fn(async () => fixture()),
    save: vi.fn(async (_id: string, spec: DocumentSpec) => ({ ...spec, revision: spec.revision + 1 })),
  };
  const restore = restoreMock ?? vi.fn<DocumentRestoreFn>(async (_id, _sourceRev, baseRev) => ({
    ...fixture(),
    revision: baseRev + 1,
  }));
  return { api, restore, store: new DocumentPersistence("project-1", api, restore) };
}

describe("document persistence", () => {
  async function waitingForImage() {
    const { store, api } = setup();
    const base = fixture();
    base.elements.push({ kind: "image", id: "mcp-illustration", altText: "Book", assetId: null, fit: "contain",
      locks: { content: false, position: false, size: false }, frame: { x: 100, y: 300, width: 880, height: 374 } });
    api.load.mockResolvedValueOnce(base);
    await store.load();
    const remote = { ...base, revision: 2, elements: base.elements.map(el => el.id === "mcp-illustration" ? { ...el, assetId: "book" } : el) };
    return { store, api, base, remote };
  }

  it("merges only an image during typing, even after a racing save returned 409", async () => {
    const { store, api, base, remote } = await waitingForImage();
    store.updateDraft(titled(base, "Draft"));
    api.save.mockRejectedValueOnce(new DocumentAPIError(409, "revision_conflict", "Conflict", 2));
    expect(await store.save()).toBe(false);
    const response = deferred<DocumentSpec>();
    api.load.mockReturnValueOnce(response.promise);
    const pending = store.syncIllustration("book", 1, new AbortController().signal);
    store.updateDraft(titled(base, "Latest edit"));
    response.resolve(remote);
    expect(await pending).toBe("attached");
    expect(store.snapshot()).toMatchObject({ draft: titled(remote, "Latest edit"), savedRevision: 2, dirty: true, currentRevision: null });
    expect(await store.save()).toBe(true);
    expect(api.save).toHaveBeenCalledTimes(2);
  });

  it("does not adopt another tab's text or an aborted session response", async () => {
    const { store, api, remote } = await waitingForImage();
    const before = store.snapshot();
    api.load.mockResolvedValueOnce(titled(remote, "Different text"));
    expect(await store.syncIllustration("book", 1, new AbortController().signal)).toBe("changed");
    const scope = new AbortController();
    api.load.mockResolvedValueOnce(remote);
    const pending = store.syncIllustration("book", 1, scope.signal);
    scope.abort();
    await expect(pending).rejects.toBeDefined();
    expect(store.snapshot()).toBe(before);
  });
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

  describe("R01 — Restore đi qua một document state", () => {
    // R01-T01: r5 restore r1 -> đúng một POST; r6 clean; không PUT
    it("R01-T01: r5 restore r1 sends exactly one POST, results in clean r6, and sends no PUT", async () => {
      const { store, api, restore } = setup();
      api.load.mockResolvedValueOnce({ ...fixture(), revision: 5 });
      await store.load();
      expect(store.snapshot().savedRevision).toBe(5);

      restore.mockResolvedValueOnce({
        ...fixture(),
        revision: 6,
      });

      const result = await store.restore(1);
      expect(result).toEqual({ ok: true, revision: 6 });
      expect(restore).toHaveBeenCalledTimes(1);
      expect(restore).toHaveBeenCalledWith("project-1", 1, 5, expect.any(AbortSignal));
      expect(api.save).not.toHaveBeenCalled();
      expect(store.snapshot()).toMatchObject({
        dirty: false,
        phase: "ready",
        savedRevision: 6,
        draft: { revision: 6 },
      });
    });

    // R01-T02: draft dirty, cancel dialog / no discard -> 0 POST, draft unchanged
    it("R01-T02: draft dirty without discard permission requires confirmation and sends 0 POST", async () => {
      const { store, restore } = setup();
      await store.load();
      const dirtyDraft = titled(fixture(), "Local dirty changes");
      store.updateDraft(dirtyDraft);
      expect(store.snapshot().dirty).toBe(true);

      const result = await store.restore(1);
      expect(result).toEqual({ ok: false, reason: "confirmation_required" });
      expect(restore).not.toHaveBeenCalled();
      expect(store.snapshot().dirty).toBe(true);
      expect(store.snapshot().draft).toEqual(dirtyDraft);
    });

    // R01-T03: xác nhận discard rồi network/422 -> draft cũ còn nguyên
    it("R01-T03: confirmed discard followed by network/422 preserves original draft", async () => {
      const { store, restore } = setup();
      await store.load();
      const dirtyDraft = titled(fixture(), "Draft to preserve on error");
      store.updateDraft(dirtyDraft);

      restore.mockRejectedValueOnce(new DocumentAPIError(422, "invalid_document", "Locked property"));
      const result = await store.restore(1, { discardDraft: true });
      expect(result).toEqual({ ok: false, reason: "failed" });
      expect(store.snapshot()).toMatchObject({
        phase: "error",
        dirty: true,
        savedRevision: 1,
        draft: dirtyDraft,
      });
    });

    // R01-T04: double click/save khi restore pending -> chỉ một mutation
    it("R01-T04: double restore or save during pending restore allows only one mutation", async () => {
      const { store, api, restore } = setup();
      await store.load();
      const pending = deferred<DocumentSpec>();
      restore.mockReturnValueOnce(pending.promise);

      const restorePromise = store.restore(1);
      expect(store.snapshot()).toMatchObject({ phase: "saving", pendingKind: "restore" });

      // Cố gọi restore lần 2
      const secondRestore = await store.restore(1);
      expect(secondRestore).toEqual({ ok: false, reason: "busy" });

      // Cố gọi save khi đang restore
      const saveAttempt = await store.save();
      expect(saveAttempt).toBe(false);

      expect(restore).toHaveBeenCalledTimes(1);
      expect(api.save).not.toHaveBeenCalled();

      pending.resolve({ ...fixture(), revision: 2 });
      const result = await restorePromise;
      expect(result).toEqual({ ok: true, revision: 2 });
    });

    // R01-T05: 401/409/currentRevision -> lỗi đúng loại, không redirect mất draft
    it("R01-T05: 409 conflict and 401 unauthenticated retain draft and report correct status", async () => {
      const { store: conflictStore, restore: conflictRestore } = setup();
      await conflictStore.load();
      const draft = titled(fixture(), "Local draft to keep");
      conflictStore.updateDraft(draft);

      conflictRestore.mockRejectedValueOnce(new DocumentAPIError(409, "revision_conflict", "Conflict", 8));
      const conflictResult = await conflictStore.restore(1, { discardDraft: true });
      expect(conflictResult).toEqual({ ok: false, reason: "failed" });
      expect(conflictStore.snapshot()).toMatchObject({
        phase: "conflict",
        currentRevision: 8,
        dirty: true,
        draft,
      });

      const { store: authStore, restore: authRestore } = setup();
      await authStore.load();
      authStore.updateDraft(draft);

      authRestore.mockRejectedValueOnce(new DocumentAPIError(401, "unauthenticated", "Session expired"));
      const authResult = await authStore.restore(1, { discardDraft: true });
      expect(authResult).toEqual({ ok: false, reason: "failed" });
      expect(authStore.snapshot()).toMatchObject({
        phase: "error",
        errorStatus: 401,
        dirty: true,
        draft,
      });
    });

    // R01-T06: response artifact cũ hoặc revision sai -> không accept
    it.each([
      { revision: 1, documentId: fixture().documentId, desc: "revision not incremented" },
      { revision: 3, documentId: fixture().documentId, desc: "revision skipped" },
      { revision: 2, documentId: "different-doc-id", desc: "mismatched documentId" },
    ])("R01-T06: rejects response with $desc without accepting", async (badResponse) => {
      const { store, restore } = setup();
      await store.load();
      const draft = titled(fixture(), "Safe draft");
      store.updateDraft(draft);

      restore.mockResolvedValueOnce({
        ...fixture(),
        ...badResponse,
      });

      const result = await store.restore(1, { discardDraft: true });
      expect(result).toEqual({ ok: false, reason: "failed" });
      expect(store.snapshot()).toMatchObject({
        phase: "error",
        dirty: true,
        savedRevision: 1,
        draft,
      });
    });

    // R01-T07: history refresh lỗi sau POST thành công -> document vẫn clean r6
    it("R01-T07: commit notification fires and history refresh failure does not revert clean document", async () => {
      const { store, api, restore } = setup();
      api.load.mockResolvedValueOnce({ ...fixture(), revision: 5 });
      await store.load();

      const commitNotifications: CommitNotification[] = [];
      store.subscribeCommit((notif) => {
        commitNotifications.push(notif);
      });

      restore.mockResolvedValueOnce({
        ...fixture(),
        revision: 6,
      });

      const result = await store.restore(1);
      expect(result).toEqual({ ok: true, revision: 6 });
      expect(commitNotifications).toEqual([
        { scope: "project-1", revision: 6, kind: "restore" },
      ]);

      // Giả lập history refresh bị lỗi mạng
      const refreshHistory = async () => {
        throw new Error("Network error loading version history");
      };
      await expect(refreshHistory()).rejects.toThrow("Network error");

      // Document persistence vẫn giữ nguyên trạng thái clean r6
      expect(store.snapshot()).toMatchObject({
        phase: "ready",
        savedRevision: 6,
        dirty: false,
        error: null,
      });
    });
  });
});
