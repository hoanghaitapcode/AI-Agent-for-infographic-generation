"use client";

import type { DocumentElement, DocumentSpec } from "../../editor/types";

export interface VersionPreviewModalProps {
  revision: number | null;
  spec: DocumentSpec | null;
  loading?: boolean;
  error?: string | null;
  onClose: () => void;
  onRestore?: (revision: number) => void;
}

export function VersionPreviewModal({
  revision,
  spec,
  loading = false,
  error = null,
  onClose,
  onRestore,
}: VersionPreviewModalProps) {
  if (revision === null) return null;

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
            onClick={onClose}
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
        <div className="flex items-center justify-between border-t border-slate-200 bg-slate-50 px-6 py-3 rounded-b-xl">
          <p className="text-xs text-slate-500">
            Đóng xem trước để tiếp tục chỉnh sửa bản nháp hiện tại.
          </p>
          <div className="flex items-center gap-3">
            {onRestore && (
              <button
                type="button"
                onClick={() => onRestore(revision)}
                className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-semibold text-white shadow-sm hover:bg-emerald-700 transition-colors"
              >
                Khôi phục bản này (r{revision})
              </button>
            )}
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-xs font-medium text-slate-700 shadow-xs hover:bg-slate-100 transition-colors"
            >
              Đóng xem trước
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
