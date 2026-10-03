import type { DocumentPersistence } from "../persistence";

export type ApplyImageResultSuccess = {
  success: true;
  assetId: string;
};

export type ApplyImageResultConflict = {
  success: false;
  reason: "revision_changed" | "element_missing" | "invalid_kind" | "content_locked" | "update_failed";
  message: string;
};

export type ApplyImageResultOutcome = ApplyImageResultSuccess | ApplyImageResultConflict;

/**
 * Apply result image asset ID strictly to the target image layer.
 * Enforces Document Revision, Element Existence, Image Kind, and Content Lock invariants.
 */
export async function applyImageResult(
  persistence: DocumentPersistence,
  targetElementId: string,
  baseRevision: number,
  newAssetId: string
): Promise<ApplyImageResultOutcome> {
  const snapshot = persistence.snapshot();
  const draft = snapshot.draft;

  if (!draft) {
    return {
      success: false,
      reason: "element_missing",
      message: "Không tìm thấy tài liệu trong bản nháp.",
    };
  }

  // Check 1: Base Revision Invariant
  if (draft.revision !== baseRevision) {
    return {
      success: false,
      reason: "revision_changed",
      message: `Tài liệu đã thay đổi phiên bản (hiện tại: r${draft.revision}, khi yêu cầu: r${baseRevision}). Không tự động áp dụng.`,
    };
  }

  // Check 2: Target Element Invariant
  const targetElement = draft.elements.find((el) => el.id === targetElementId);
  if (!targetElement) {
    return {
      success: false,
      reason: "element_missing",
      message: "Phần tử mục tiêu không còn tồn tại trong tài liệu.",
    };
  }

  // Check 3: Kind Invariant
  if (targetElement.kind !== "image") {
    return {
      success: false,
      reason: "invalid_kind",
      message: "Phần tử mục tiêu không phải là loại hình ảnh (image element).",
    };
  }

  // Check 4: Lock Invariant (locks.content)
  if (targetElement.locks?.content) {
    return {
      success: false,
      reason: "content_locked",
      message: "Nội dung phần tử hình ảnh đang bị khóa (content locked).",
    };
  }

  // Update ONLY target image element assetId, preserving frame, locks, fit, altText, and other elements
  const nextElements = draft.elements.map((el) => {
    if (el.id === targetElementId && el.kind === "image") {
      return {
        ...el,
        assetId: newAssetId,
      };
    }
    return el;
  });

  const updated = persistence.updateDraft({
    ...draft,
    elements: nextElements,
  });

  if (!updated) {
    return {
      success: false,
      reason: "update_failed",
      message: "Không thể cập nhật bản nháp.",
    };
  }

  const saved = await persistence.save();
  if (!saved) {
    // If save fails due to revision conflict or network error, return conflict
    const state = persistence.snapshot();
    return {
      success: false,
      reason: state.phase === "conflict" ? "revision_changed" : "update_failed",
      message: state.error ?? "Không thể lưu tài liệu sau khi thay đổi ảnh.",
    };
  }

  return {
    success: true,
    assetId: newAssetId,
  };
}
