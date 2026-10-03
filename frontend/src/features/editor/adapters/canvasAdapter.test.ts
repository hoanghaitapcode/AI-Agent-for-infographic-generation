import { describe, expect, it } from "vitest";
import { fixture } from "../tests/fixture";
import {
  cloneDocumentSpec,
  serializeCanvasToSpec,
  toCanvasLayers,
  updateElementInSpec,
  updateFrameInSpec,
  updateTextInSpec,
} from "./canvasAdapter";
import type { DocumentSpec, TextElement } from "../types";

function deepFreeze<T>(obj: T): T {
  if (obj !== null && typeof obj === "object") {
    Object.values(obj).forEach(deepFreeze);
    Object.freeze(obj);
  }
  return obj;
}

describe("canvasAdapter", () => {
  it("clones DocumentSpec correctly without mutating original", () => {
    const original = fixture();
    const cloned = cloneDocumentSpec(original);
    expect(cloned).toEqual(original);
    expect(cloned).not.toBe(original);
  });

  it("preserves layer order, frame, style, locks, documentId, and revision in round-trip", () => {
    const original = fixture();
    const layers = toCanvasLayers(original);

    expect(layers).toHaveLength(original.elements.length);
    expect(layers[0].element.id).toBe("title-01");
    expect(layers[1].element.id).toBe("panel-01");
    expect(layers[2].element.id).toBe("illustration-01");

    const roundTrip = serializeCanvasToSpec(layers, original);
    expect(roundTrip).toEqual(original);
  });

  it("updates a text element, preserving documentId, revision, and other elements", () => {
    const original = fixture();
    const newText = "Quy trình thực hiện đồ án (Đã cập nhật tiếng Việt có dấu)";

    const { success, nextSpec } = updateTextInSpec(original, "title-01", newText);

    expect(success).toBe(true);
    expect(nextSpec.documentId).toBe(original.documentId);
    expect(nextSpec.revision).toBe(original.revision);
    expect(nextSpec.schemaVersion).toBe(original.schemaVersion);

    const updatedTextElement = nextSpec.elements.find((el) => el.id === "title-01") as TextElement;
    expect(updatedTextElement.text).toBe(newText);
    expect(updatedTextElement.style).toEqual((original.elements[0] as TextElement).style);

    // Other elements remain untouched
    expect(nextSpec.elements[1]).toEqual(original.elements[1]);
    expect(nextSpec.elements[2]).toEqual(original.elements[2]);
  });

  it("does not mutate deeply frozen DocumentSpec (DocumentPersistence immutable contract)", () => {
    const frozen = deepFreeze(fixture());
    expect(Object.isFrozen(frozen)).toBe(true);
    expect(Object.isFrozen(frozen.elements[0])).toBe(true);
    expect(Object.isFrozen(frozen.elements[0].frame)).toBe(true);

    const { success, nextSpec } = updateTextInSpec(frozen, "title-01", "Nội dung bất biến");

    expect(success).toBe(true);
    expect((nextSpec.elements[0] as TextElement).text).toBe("Nội dung bất biến");
    // Original must still have original text
    expect((frozen.elements[0] as TextElement).text).toBe("Quy trình thực hiện đồ án");
  });

  it("enforces locks.content: rejects text edit when content is locked", () => {
    const original = fixture();
    // panel-01 has locks.content = true in fixture
    expect(original.elements[1].locks.content).toBe(true);

    // Try updating text on shape or locked content
    const resShape = updateTextInSpec(original, "panel-01", "Không thể sửa");
    expect(resShape.success).toBe(false);

    // Now set locks.content = true on title-01
    const lockedTitleSpec: DocumentSpec = {
      ...original,
      elements: original.elements.map((el) =>
        el.id === "title-01" ? { ...el, locks: { ...el.locks, content: true } } : el
      ),
    };

    const resLocked = updateTextInSpec(lockedTitleSpec, "title-01", "Thử sửa");
    expect(resLocked.success).toBe(false);
    expect(resLocked.reason).toBe("content_locked");
  });

  it("enforces locks.position: rejects position & rotation changes when locked", () => {
    const original = fixture();
    const lockedPosSpec: DocumentSpec = {
      ...original,
      elements: original.elements.map((el) =>
        el.id === "title-01" ? { ...el, locks: { ...el.locks, position: true } } : el
      ),
    };

    const nextSpec = updateElementInSpec(lockedPosSpec, "title-01", (el) => ({
      ...el,
      frame: {
        ...el.frame,
        x: 999,
        y: 888,
        rotation: 45,
      },
    }));

    const titleEl = nextSpec.elements.find((el) => el.id === "title-01")!;
    // x, y, rotation must revert to original locked values
    expect(titleEl.frame.x).toBe(80);
    expect(titleEl.frame.y).toBe(60);
    expect(titleEl.frame.rotation).toBe(0);
  });

  it("enforces locks.size: rejects width & height changes when locked", () => {
    const original = fixture();
    const lockedSizeSpec: DocumentSpec = {
      ...original,
      elements: original.elements.map((el) =>
        el.id === "title-01" ? { ...el, locks: { ...el.locks, size: true } } : el
      ),
    };

    const nextSpec = updateElementInSpec(lockedSizeSpec, "title-01", (el) => ({
      ...el,
      frame: {
        ...el.frame,
        width: 1500,
        height: 800,
      },
    }));

    const titleEl = nextSpec.elements.find((el) => el.id === "title-01")!;
    expect(titleEl.frame.width).toBe(920);
    expect(titleEl.frame.height).toBe(100);
  });

  it("handles frame updates gracefully", () => {
    const original = fixture();
    const { success, nextSpec } = updateFrameInSpec(original, "title-01", {
      x: 100,
      y: 120,
    });

    expect(success).toBe(true);
    const titleEl = nextSpec.elements.find((el) => el.id === "title-01")!;
    expect(titleEl.frame.x).toBe(100);
    expect(titleEl.frame.y).toBe(120);
    // Other frame fields preserved
    expect(titleEl.frame.width).toBe(920);
    expect(titleEl.frame.height).toBe(100);
  });
});
