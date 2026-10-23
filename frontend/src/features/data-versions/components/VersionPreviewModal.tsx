"use client";

import { useState } from "react";
import type { DocumentElement, DocumentSpec } from "../../editor/types";

export interface VersionPreviewModalProps {
  revision: number | null;
  baseRevision?: number;
  spec: DocumentSpec | null;
  loading?: boolean;
  error?: string | null;
  isRestoring?: boolean;
  restoreError?: string | null;
  restoreErrorCode?: string | null;
  currentRevision?: number | null;
  isDirty?: boolean;
  onClearRestoreError?: () => void;
  onClose: () => void;
  onRestore?: (revision: number, options?: { discardDraft?: boolean }) => Promise<void> | void;
  onExport?: (revision: number) => Promise<void> | void;
  isExporting?: boolean;
  exportError?: string | null;
  onClearExportError?: () => void;
}

export function VersionPreviewModal({
  revision,
  baseRevision,
  spec,
  loading = false,
  error = null,
  isRestoring = false,
  restoreError = null,
  restoreErrorCode = null,
  currentRevision = null,
  isDirty = false,
  onClearRestoreError,
  onClose,
  onRestore,
  onExport,
  isExporting = false,
  exportError = null,
  onClearExportError,
}: VersionPreviewModalProps) {
  const [confirmingRevision, setConfirmingRevision] = useState<number | null>(
    null
  );
  const confirmingRestore =
    revision !== null && confirmingRevision === revision;

  if (revision === null) return null;

  const handleClose = () => {
    onClearExportError?.();
    onClose();
  };

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="preview-modal-title"
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
    >
      <div className="relative flex max-h-[90vh] w-full max-w-2xl flex-col rounded-xl border border-slate-200 bg-white shadow-2xl">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-slate-200 px-6 py-4">
          <div className="flex items-center gap-3">
            <h2
              id="preview-modal-title"
              className="text-lg font-bold text-slate-900"
            >
              Xem trước phiên bản r{revision}
            </h2>
            <span className="rounded-full bg-blue-100 px-2.5 py-0.5 text-xs font-semibold text-blue-800">
              Chỉ đọc (Read-only)
            </span>
          </div>
          <button
            type="button"
            onClick={handleClose}
            aria-label="Đóng cửa sổ xem trước"
            className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
          >
            <svg
              className="h-5 w-5"
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
            >
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={2}
                d="M6 18L18 6M6 6l12 12"
              />
            </svg>
          </button>
        </div>

        {/* Notice alert */}
        <div className="bg-amber-50 border-b border-amber-200 px-6 py-3">
          <p className="text-xs text-amber-900 leading-relaxed">
            <span className="font-semibold">Lưu ý:</span> Bạn đang ở chế độ xem
            trước snapshot lịch sử. Bản nháp và nội dung đang chỉnh sửa trên
            canvas của bạn hoàn toàn được giữ nguyên và không bị thay thế.
          </p>
        </div>

        {/* Body content */}
        <div className="flex-1 overflow-y-auto p-6 space-y-5">
          {loading && (
            <div className="flex flex-col items-center justify-center py-12 text-slate-500">
              <div className="h-8 w-8 animate-spin rounded-full border-4 border-emerald-500 border-t-transparent" />
              <p className="mt-3 text-sm">Đang tải bản sao r{revision}...</p>
            </div>
          )}

          {error && (
            <div
              role="alert"
              className="rounded-lg border border-red-200 bg-red-50 p-4 text-sm text-red-800"
            >
              <p className="font-semibold">Lỗi tải bản sao:</p>
              <p className="mt-1">{error}</p>
            </div>
          )}

          {exportError && (
            <div
              role="alert"
              className="rounded-lg border border-red-300 bg-red-50 p-3.5 text-xs text-red-900 space-y-1"
            >
              <div className="flex items-center gap-1.5 font-bold text-red-800">
                <span>❌ Lỗi xuất ảnh PNG:</span>
                <span>{exportError}</span>
              </div>
              <p className="text-red-700 leading-relaxed">
                Không thể hoàn tất xuất file do tài nguyên (ảnh hoặc font) không tải được hoặc bị lỗi CORS.
              </p>
            </div>
          )}

          {!loading && !error && spec && (
            <div className="space-y-4">
              {/* Document Metadata Summary */}
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs">
                <div className="p-3 rounded-lg bg-slate-50 border border-slate-200">
                  <span className="text-slate-500 block">Revision</span>
                  <span className="font-semibold text-slate-900 text-sm">
                    r{spec.revision}
                  </span>
                </div>
                <div className="p-3 rounded-lg bg-slate-50 border border-slate-200">
                  <span className="text-slate-500 block">Kích thước Canvas</span>
                  <span className="font-semibold text-slate-900 text-sm">
                    {spec.canvas.width} × {spec.canvas.height}
                  </span>
                </div>
                <div className="p-3 rounded-lg bg-slate-50 border border-slate-200">
                  <span className="text-slate-500 block">Màu nền</span>
                  <div className="flex items-center gap-1.5 mt-0.5">
                    <span
                      className="inline-block h-4 w-4 rounded-sm border border-slate-300"
                      style={{ backgroundColor: spec.canvas.backgroundColor }}
                    />
                    <span className="font-semibold text-slate-900">
                      {spec.canvas.backgroundColor}
                    </span>
                  </div>
                </div>
                <div className="p-3 rounded-lg bg-slate-50 border border-slate-200">
                  <span className="text-slate-500 block">Số phần tử</span>
                  <span className="font-semibold text-slate-900 text-sm">
                    {spec.elements.length} layer
                  </span>
                </div>
              </div>

              {/* Elements List Preview */}
              <div>
                <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-500 mb-2">
                  Danh sách phần tử trong snapshot
                </h3>
                <div className="space-y-2 max-h-60 overflow-y-auto pr-1">
                  {spec.elements.map((element: DocumentElement, idx) => (
                    <div
                      key={element.id || idx}
                      className="p-3 rounded-lg border border-slate-200 bg-slate-50/50 flex items-start justify-between text-xs"
                    >
                      <div className="space-y-1">
                        <div className="flex items-center gap-2">
                          <span
                            className={`px-1.5 py-0.5 rounded font-mono text-[10px] uppercase font-bold ${
                              element.kind === "text"
                                ? "bg-purple-100 text-purple-800"
                                : element.kind === "shape"
                                ? "bg-amber-100 text-amber-800"
                                : "bg-cyan-100 text-cyan-800"
                            }`}
                          >
                            {element.kind}
                          </span>
                          <span className="font-medium text-slate-700">
                            Layer #{idx + 1}
                          </span>
                        </div>
                        {element.kind === "text" && (
                          <p className="text-slate-900 italic font-serif truncate max-w-md">
                            &quot;{element.text}&quot;
                          </p>
                        )}
                        {element.kind === "shape" && (
                          <p className="text-slate-600">
                            Loại hình: {element.shapeType} | Fill:{" "}
                            {element.style.fill}
                          </p>
                        )}
                        {element.kind === "image" && (
                          <p className="text-slate-600">
                            Ảnh ({element.fit}) | Alt: {element.altText || "(trống)"}
                          </p>
                        )}
                      </div>
                      <span className="text-slate-400 font-mono text-[11px] shrink-0">
                        {element.frame.width}×{element.frame.height}
                      </span>
                    </div>
                  ))}
                  {spec.elements.length === 0 && (
                    <p className="text-xs text-slate-400 italic py-2">
                      Bản sao không có phần tử nào.
                    </p>
                  )}
                </div>
              </div>
            </div>
          )}
        </div>

        {/* Footer actions */}
        {confirmingRestore ? (
          <div
            role="region"
            aria-label="Xác nhận khôi phục"
            className="border-t border-amber-200 bg-amber-50/90 p-5 rounded-b-xl space-y-3"
          >
            <div className="flex items-start gap-3">
              <span className="text-xl shrink-0" aria-hidden="true">
                ⚠️
              </span>
              <div className="text-xs text-amber-950 space-y-1">
                <p className="font-bold text-sm">
                  Xác nhận khôi phục phiên bản r{revision}
                </p>
                <p className="text-amber-900 leading-relaxed">
                  {isDirty ? (
                    <>
                      Bản nháp hiện tại có thay đổi chưa lưu. Thao tác này sẽ tạo một phiên bản mới (
                      <strong>r{(baseRevision ?? revision) + 1}</strong>) từ bản sao r{revision} và{" "}
                      <strong>thay thế bản nháp hiện tại</strong> trên canvas của bạn.
                    </>
                  ) : (
                    <>
                      Thao tác này sẽ tạo một phiên bản mới (
                      <strong>r{(baseRevision ?? revision) + 1}</strong>) từ nội dung của bản sao r{revision} và{" "}
                      <strong>thay thế bản nháp hiện tại</strong> trên canvas của bạn.
                    </>
                  )}
                </p>
              </div>
            </div>

            {restoreError && (
              <div
                role="alert"
                className="rounded-lg border border-red-300 bg-red-50 p-3 text-xs text-red-900 space-y-1.5"
              >
                <div className="flex items-center gap-1.5 font-bold text-red-800">
                  <span>❌ Lỗi khôi phục:</span>
                  <span>{restoreError}</span>
                </div>
                {(restoreErrorCode === "invalid_document" ||
                  restoreError.includes("khóa") ||
                  restoreError.includes("lock")) && (
                  <p className="font-medium text-red-850 bg-red-100 p-2 rounded border border-red-200 leading-relaxed">
                    💡 <strong>Hướng dẫn:</strong> Một số thuộc tính trên bản nháp hiện tại đang bị khóa (Locked). Vui lòng đóng cửa sổ này, mở khóa các phần tử bị khóa trên canvas, lưu lại (Save) rồi tiến hành khôi phục.
                  </p>
                )}
                {restoreErrorCode === "revision_conflict" && (
                  <p className="font-medium text-red-850 bg-red-100 p-2 rounded border border-red-200 leading-relaxed">
                    💡 <strong>Hướng dẫn:</strong> Phiên bản trên máy chủ đã thay đổi{currentRevision ? ` (r${currentRevision})` : ""}. Vui lòng làm mới danh sách phiên bản và thử lại.
                  </p>
                )}
                {(restoreErrorCode === "unauthenticated" ||
                  restoreError.includes("hết hạn") ||
                  restoreError.includes("Đăng nhập lại")) && (
                  <p className="font-medium text-red-850 bg-red-100 p-2 rounded border border-red-200 leading-relaxed">
                    💡 <strong>Hướng dẫn:</strong> Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại ở tab khác; bản nháp của bạn vẫn được giữ nguyên.
                  </p>
                )}
                {(restoreErrorCode === "network_error" ||
                  restoreError.includes("kết nối") ||
                  restoreError.includes("Mất kết nối")) && (
                  <p className="font-medium text-red-850 bg-red-100 p-2 rounded border border-red-200 leading-relaxed">
                    💡 <strong>Hướng dẫn:</strong> Mất kết nối tới máy chủ. Vui lòng kiểm tra lại kết nối; bản nháp của bạn vẫn được giữ nguyên.
                  </p>
                )}
              </div>
            )}

            <div className="flex items-center justify-end gap-2.5 pt-1">
              <button
                type="button"
                disabled={isRestoring}
                onClick={() => {
                  setConfirmingRevision(null);
                  onClearRestoreError?.();
                }}
                className="rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-xs font-medium text-slate-700 shadow-xs hover:bg-slate-50 transition-colors disabled:opacity-50"
              >
                {isDirty ? "Giữ bản nháp" : "Hủy bỏ"}
              </button>
              <button
                type="button"
                disabled={isRestoring}
                onClick={() => onRestore?.(revision, { discardDraft: isDirty })}
                className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-semibold text-white shadow-xs hover:bg-emerald-700 transition-colors disabled:opacity-50 flex items-center gap-1.5"
              >
                {isRestoring ? (
                  <>
                    <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-white border-t-transparent" />
                    Đang khôi phục...
                  </>
                ) : isDirty ? (
                  "Khôi phục và thay thế"
                ) : (
                  "Xác nhận thay thế bản nháp"
                )}
              </button>
            </div>
          </div>
        ) : (
          <div className="flex items-center justify-between border-t border-slate-200 bg-slate-50 px-6 py-3 rounded-b-xl">
            <p className="text-xs text-slate-500">
              Đóng xem trước để tiếp tục chỉnh sửa bản nháp hiện tại.
            </p>
            <div className="flex items-center gap-3">
              {onExport && (
                <button
                  type="button"
                  disabled={isExporting || loading || !!error}
                  onClick={() => onExport(revision)}
                  className="rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-700 shadow-xs hover:bg-slate-50 transition-colors disabled:opacity-50 flex items-center gap-1.5"
                >
                  {isExporting ? (
                    <>
                      <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-slate-600 border-t-transparent" />
                      Đang xuất PNG...
                    </>
                  ) : (
                    <>
                      <svg
                        className="w-3.5 h-3.5"
                        fill="none"
                        stroke="currentColor"
                        viewBox="0 0 24 24"
                      >
                        <path
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          strokeWidth={2}
                          d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4"
                        />
                      </svg>
                      Xuất PNG (r{revision})
                    </>
                  )}
                </button>
              )}
              {onRestore && (
                <button
                  type="button"
                  onClick={() => setConfirmingRevision(revision)}
                  className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-semibold text-white shadow-sm hover:bg-emerald-700 transition-colors"
                >
                  Khôi phục bản này (r{revision})
                </button>
              )}
              <button
                type="button"
                onClick={handleClose}
                className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-xs font-medium text-slate-700 shadow-xs hover:bg-slate-100 transition-colors"
              >
                Đóng xem trước
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
