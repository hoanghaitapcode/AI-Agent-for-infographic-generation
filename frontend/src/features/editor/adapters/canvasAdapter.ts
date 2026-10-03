import type {
  DocumentElement,
  DocumentSpec,
  Frame,
} from "../types";

export type CanvasLayerItem = {
  element: DocumentElement;
  layerIndex: number;
};

/**
 * Deep clones a DocumentSpec safely, even if original is frozen with Object.freeze.
 */
export function cloneDocumentSpec(spec: DocumentSpec): DocumentSpec {
  return structuredClone(spec);
}

/**
 * Maps DocumentSpec elements to CanvasLayerItems preserving layer order (0 is bottom, n-1 is top).
 */
export function toCanvasLayers(spec: DocumentSpec): CanvasLayerItem[] {
  return spec.elements.map((element, index) => ({
    element: structuredClone(element),
    layerIndex: index,
  }));
}

/**
 * Update a specific element in DocumentSpec immutably, preserving:
 * - documentId and revision
 * - canvas and theme settings
 * - layer order and all other elements
 * - locks constraints (position, size, content)
 */
export function updateElementInSpec(
  originalSpec: DocumentSpec,
  elementId: string,
  updater: (currentElement: DocumentElement) => DocumentElement
): DocumentSpec {
  const targetIndex = originalSpec.elements.findIndex((el) => el.id === elementId);
  if (targetIndex === -1) {
    return originalSpec;
  }

  const current = originalSpec.elements[targetIndex];
  const candidate = updater(structuredClone(current));

  // Enforce Locks
  const locks = current.locks;
  let finalElement = candidate;

  // Enforce Position Lock: frame.x, frame.y, frame.rotation cannot change
  if (locks?.position) {
    finalElement = {
      ...finalElement,
      frame: {
        ...finalElement.frame,
        x: current.frame.x,
        y: current.frame.y,
        rotation: current.frame.rotation,
      },
    };
  }

  // Enforce Size Lock: frame.width, frame.height cannot change
  if (locks?.size) {
    finalElement = {
      ...finalElement,
      frame: {
        ...finalElement.frame,
        width: current.frame.width,
        height: current.frame.height,
      },
    };
  }

  // Enforce Content Lock: text, style, shapeType, assetId cannot change
  if (locks?.content) {
    if (current.kind === "text" && finalElement.kind === "text") {
      finalElement = {
        ...finalElement,
        text: current.text,
        role: current.role,
        style: structuredClone(current.style),
      };
    } else if (current.kind === "shape" && finalElement.kind === "shape") {
      finalElement = {
        ...finalElement,
        shapeType: current.shapeType,
        style: structuredClone(current.style),
      };
    } else if (current.kind === "image" && finalElement.kind === "image") {
      finalElement = {
        ...finalElement,
        assetId: current.assetId,
        fit: current.fit,
        altText: current.altText,
      };
    }
  }

  // Preserve element ID and locks integrity
  finalElement = {
    ...finalElement,
    id: current.id,
    locks: structuredClone(current.locks),
  };

  const nextElements = originalSpec.elements.map((el, idx) =>
    idx === targetIndex ? finalElement : structuredClone(el)
  );

  return {
    schemaVersion: originalSpec.schemaVersion,
    documentId: originalSpec.documentId,
    revision: originalSpec.revision,
    canvas: structuredClone(originalSpec.canvas),
    theme: structuredClone(originalSpec.theme),
    elements: nextElements,
  };
}

/**
 * Specifically updates the text of a TextElement in a DocumentSpec.
 * Returns a new DocumentSpec if successful; returns original if element is missing or content locked.
 */
export function updateTextInSpec(
  spec: DocumentSpec,
  elementId: string,
  newText: string
): { success: boolean; nextSpec: DocumentSpec; reason?: string } {
  const element = spec.elements.find((el) => el.id === elementId);
  if (!element) {
    return { success: false, nextSpec: spec, reason: "element_not_found" };
  }
  if (element.kind !== "text") {
    return { success: false, nextSpec: spec, reason: "not_a_text_element" };
  }
  if (element.locks?.content) {
    return { success: false, nextSpec: spec, reason: "content_locked" };
  }

  const nextSpec = updateElementInSpec(spec, elementId, (el) => {
    if (el.kind === "text") {
      return {
        ...el,
        text: newText,
      };
    }
    return el;
  });

  return { success: true, nextSpec };
}

/**
 * Specifically updates element frame (x, y, width, height, rotation) respecting position & size locks.
 */
export function updateFrameInSpec(
  spec: DocumentSpec,
  elementId: string,
  frameDelta: Partial<Frame>
): { success: boolean; nextSpec: DocumentSpec; reason?: string } {
  const element = spec.elements.find((el) => el.id === elementId);
  if (!element) {
    return { success: false, nextSpec: spec, reason: "element_not_found" };
  }

  const nextSpec = updateElementInSpec(spec, elementId, (el) => {
    return {
      ...el,
      frame: {
        ...el.frame,
        ...frameDelta,
      },
    };
  });

  return { success: true, nextSpec };
}

/**
 * Validates round-trip fidelity between Canvas and DocumentSpec.
 */
export function serializeCanvasToSpec(
  layers: CanvasLayerItem[],
  baseSpec: DocumentSpec
): DocumentSpec {
  // Sort layers strictly by layerIndex
  const sortedLayers = [...layers].sort((a, b) => a.layerIndex - b.layerIndex);

  return {
    schemaVersion: baseSpec.schemaVersion,
    documentId: baseSpec.documentId,
    revision: baseSpec.revision,
    canvas: structuredClone(baseSpec.canvas),
    theme: structuredClone(baseSpec.theme),
    elements: sortedLayers.map((l) => structuredClone(l.element)),
  };
}
