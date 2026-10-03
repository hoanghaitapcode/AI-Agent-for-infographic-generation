import { renderSpecToCanvas } from "./canvasRenderer";
import { ExportError, type ExportPngOptions, type ExportPngResult } from "./types";

export function getExportFilename(projectId: string, revision: number): string {
  const safeProject = projectId.replace(/[^a-zA-Z0-9_-]/g, "_") || "project";
  return `${safeProject}-r${revision}.png`;
}

export async function canvasToBlob(
  canvas: HTMLCanvasElement,
  type: string = "image/png"
): Promise<Blob> {
  return new Promise((resolve, reject) => {
    if (typeof canvas.toBlob === "function") {
      canvas.toBlob((blob) => {
        if (blob) {
          resolve(blob);
        } else {
          reject(
            new ExportError(
              "canvas_error",
              "Không thể tạo dữ liệu ảnh PNG từ canvas (toBlob returned null)."
            )
          );
        }
      }, type);
      return;
    }

    // Fallback nếu môi trường không có toBlob
    try {
      const dataUrl = canvas.toDataURL(type);
      const parts = dataUrl.split(",");
      const mime = parts[0].match(/:(.*?);/)?.[1] || type;
      const bstr = atob(parts[1]);
      let n = bstr.length;
      const u8arr = new Uint8Array(n);
      while (n--) {
        u8arr[n] = bstr.charCodeAt(n);
      }
      resolve(new Blob([u8arr], { type: mime }));
    } catch (err: unknown) {
      reject(
        new ExportError(
          "canvas_error",
          err instanceof Error
            ? err.message
            : "Lỗi chuyển đổi canvas thành dữ liệu ảnh."
        )
      );
    }
  });
}

export async function exportDocumentAsPng(
  options: ExportPngOptions
): Promise<ExportPngResult> {
  const { projectId, spec, isDirty = false } = options;

  // 1. Kiểm tra bản nháp chưa lưu (dirty draft)
  if (isDirty) {
    throw new ExportError(
      "dirty_draft",
      "Bản nháp có thay đổi chưa được lưu. Vui lòng lưu tài liệu trước khi xuất PNG hoặc xuất một phiên bản từ lịch sử."
    );
  }

  // 2. Định dạng tên file chuẩn có project ID và revision xác định
  const filename = getExportFilename(projectId, spec.revision);

  // 3. Render spec ra canvas
  const canvas = await renderSpecToCanvas(spec, {
    loadAsset: options.loadAsset,
    assetBaseUrl: options.assetBaseUrl,
    targetCanvas: options.targetCanvas,
  });

  // 4. Chuyển đổi thành PNG Blob
  const blob = await canvasToBlob(canvas, "image/png");

  return {
    filename,
    blob,
    width: canvas.width,
    height: canvas.height,
  };
}

export function downloadBlob(blob: Blob, filename: string): void {
  if (typeof window === "undefined" || !window.URL) return;

  const url = window.URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  anchor.style.display = "none";
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  setTimeout(() => window.URL.revokeObjectURL(url), 1000);
}
