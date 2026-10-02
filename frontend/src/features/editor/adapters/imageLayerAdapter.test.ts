import { describe, expect, it, vi } from "vitest";
import { applyImageResult } from "./imageLayerAdapter";
import { DocumentPersistence } from "../persistence";
import type { DocumentAPI } from "../api/documents";
import type { DocumentSpec } from "../types";

const sampleDoc: DocumentSpec = {
  schemaVersion: 1,
  documentId: "00000000-0000-0000-0000-000000000001",
  revision: 1,
  canvas: { width: 800, height: 600, backgroundColor: "#ffffff" },
  theme: { fontFamily: "Inter", primaryColor: "#000000" },
  elements: [
    {
      id: "elem-text-1",
      kind: "text",
      role: "heading",
      text: "Title Text",
      frame: { x: 10, y: 10, width: 200, height: 40 },
      locks: { position: false, size: false, content: false },
      style: { fontSize: 24, fontWeight: "700", color: "#000", textAlign: "left" },
    },
    {
      id: "elem-img-1",
      kind: "image",
      assetId: "old-asset-uuid",
      fit: "cover",
      altText: "Header Image",
      frame: { x: 10, y: 60, width: 400, height: 300, rotation: 0, opacity: 1 },
      locks: { position: false, size: false, content: false },
    },
    {
      id: "elem-img-locked",
      kind: "image",
      assetId: "locked-asset-uuid",
      fit: "contain",
      altText: "Locked Image",
      frame: { x: 10, y: 370, width: 100, height: 100 },
      locks: { position: true, size: true, content: true },
    },
  ],
};

function createMockAPI(initialDoc = sampleDoc): DocumentAPI {
  let current = structuredClone(initialDoc);
  return {
    load: vi.fn().mockImplementation(async () => current),
    save: vi.fn().mockImplementation(async (_pid, spec) => {
      current = { ...spec, revision: spec.revision + 1 };
      return current;
    }),
  };
}

describe("imageLayerAdapter - applyImageResult", () => {
  it("applies new assetId to valid image element and preserves frame & locks", async () => {
    const api = createMockAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const outcome = await applyImageResult(
      persistence,
      "elem-img-1",
      1, // baseRevision
      "new-asset-uuid-123"
    );

    expect(outcome.success).toBe(true);
    if (outcome.success) {
      expect(outcome.assetId).toBe("new-asset-uuid-123");
    }

    const updatedDraft = persistence.snapshot().draft;
    expect(updatedDraft).not.toBeNull();
    const targetEl = updatedDraft?.elements.find((e) => e.id === "elem-img-1");
    expect(targetEl?.kind).toBe("image");
    if (targetEl?.kind === "image") {
      expect(targetEl.assetId).toBe("new-asset-uuid-123");
      expect(targetEl.frame).toEqual({ x: 10, y: 60, width: 400, height: 300, rotation: 0, opacity: 1 });
      expect(targetEl.altText).toBe("Header Image");
    }

    // Preserves other elements
    const textEl = updatedDraft?.elements.find((e) => e.id === "elem-text-1");
    expect(textEl).toBeDefined();
  });

  it("fails if baseRevision does not match current document revision", async () => {
    const api = createMockAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const outcome = await applyImageResult(
      persistence,
      "elem-img-1",
      2, // mismatched baseRevision (current is 1)
      "new-asset-uuid-123"
    );

    expect(outcome.success).toBe(false);
    if (!outcome.success) {
      expect(outcome.reason).toBe("revision_changed");
    }
  });

  it("fails if target element does not exist", async () => {
    const api = createMockAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const outcome = await applyImageResult(
      persistence,
      "non-existent-elem",
      1,
      "new-asset-uuid-123"
    );

    expect(outcome.success).toBe(false);
    if (!outcome.success) {
      expect(outcome.reason).toBe("element_missing");
    }
  });

  it("fails if target element is not an image kind", async () => {
    const api = createMockAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const outcome = await applyImageResult(
      persistence,
      "elem-text-1", // text element
      1,
      "new-asset-uuid-123"
    );

    expect(outcome.success).toBe(false);
    if (!outcome.success) {
      expect(outcome.reason).toBe("invalid_kind");
    }
  });

  it("fails if target image element has content lock enabled", async () => {
    const api = createMockAPI();
    const persistence = new DocumentPersistence("proj-1", api);
    await persistence.load();

    const outcome = await applyImageResult(
      persistence,
      "elem-img-locked", // content locked
      1,
      "new-asset-uuid-123"
    );

    expect(outcome.success).toBe(false);
    if (!outcome.success) {
      expect(outcome.reason).toBe("content_locked");
    }
  });
});
