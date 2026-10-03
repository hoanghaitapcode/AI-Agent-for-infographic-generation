"use client";

import type { VersionSummary } from "../types";
import { VersionItem } from "./VersionItem";

export interface VersionListProps {
  versions: VersionSummary[];
  loading?: boolean;
  loadingMore?: boolean;
  hasMore?: boolean;
  error?: string | null;
  selectedRevision?: number | null;
  onPreview: (revision: number) => void;
  onLoadMore: () => void;
  onRefresh: () => void;
}

export function VersionList({
  versions,
  loading = false,
  loadingMore = false,
  hasMore = false,
  error = null,
  selectedRevision = null,
  onPreview,
  onLoadMore,
  onRefresh,
}: VersionListProps) {
  const latestRevision = versions.length > 0 ? versions[0].revision : null;

  return (
    <div className="flex flex-col h-full space-y-4">
      {/* Header with Title and Refresh */}
      <div className="flex items-center justify-between pb-2 border-b border-slate-200">
        <div>
          <h3 className="font-semibold text-slate-900 text-sm">
            Lịch sử phiên bản
          </h3>
          <p className="text-xs text-slate-500">
            {versions.length > 0
              ? `${versions.length} phiên bản đã lưu`
              : "Danh sách các bản snapshot của dự án"}
          </p>
        </div>
        <button
          type="button"
          disabled={loading || loadingMore}
          onClick={onRefresh}
          aria-label="Làm mới lịch sử phiên bản"
          className="flex items-center gap-1.5 px-2.5 py-1.5 text-xs font-medium rounded-md border border-slate-300 bg-white text-slate-700 hover:bg-slate-50 hover:text-slate-900 transition-colors disabled:opacity-50"
        >
          <svg
            className={`w-3.5 h-3.5 ${loading ? "animate-spin" : ""}`}
            fill="none"
            stroke="currentColor"
            viewBox="0 0 24 24"
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={2}
              d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"
            />
          </svg>
          Làm mới
        </button>
      </div>

      {/* Error state banner */}
      {error && (
        <div
          role="alert"
          className="p-3 rounded-lg border border-red-200 bg-red-50 text-xs text-red-800 space-y-2"
        >
          <div className="flex items-start justify-between">
            <div>
              <p className="font-semibold">Thông báo lỗi:</p>
              <p className="mt-0.5">{error}</p>
            </div>
            <button
              type="button"
              onClick={onRefresh}
              className="text-xs underline font-medium hover:text-red-950 shrink-0 ml-2"
            >
              Thử lại
            </button>
          </div>
        </div>
      )}

      {/* Loading initial list */}
      {loading && versions.length === 0 && (
        <div className="py-8 flex flex-col items-center justify-center text-slate-500">
          <div className="h-6 w-6 animate-spin rounded-full border-2 border-emerald-500 border-t-transparent" />
          <span className="text-xs mt-2">Đang tải lịch sử phiên bản...</span>
        </div>
      )}

      {/* Empty state */}
      {!loading && !error && versions.length === 0 && (
        <div className="py-8 text-center border border-dashed rounded-lg border-slate-300 p-4">
          <p className="text-xs text-slate-500">
            Chưa có phiên bản lịch sử nào cho dự án này.
          </p>
          <p className="text-[11px] text-slate-400 mt-1">
            Các snapshot sẽ tự động được ghi lại mỗi khi bạn nhấn &quot;Lưu tài liệu&quot;.
          </p>
        </div>
      )}

      {/* Versions list */}
      {versions.length > 0 && (
        <div className="space-y-2 flex-1 overflow-y-auto pr-1">
          {versions.map((v) => (
            <VersionItem
              key={v.revision}
              version={v}
              isLatest={v.revision === latestRevision}
              isSelected={v.revision === selectedRevision}
              onPreview={onPreview}
              disabled={loading || loadingMore}
            />
          ))}

          {/* Load more button */}
          {hasMore && (
            <div className="pt-2 text-center">
              <button
                type="button"
                disabled={loadingMore}
                onClick={onLoadMore}
                className="w-full py-2 px-3 text-xs font-medium text-slate-700 bg-slate-100 hover:bg-slate-200 rounded-lg transition-colors disabled:opacity-50 flex items-center justify-center gap-1.5"
              >
                {loadingMore ? (
                  <>
                    <div className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-slate-600 border-t-transparent" />
                    Đang tải thêm...
                  </>
                ) : (
                  "Tải thêm phiên bản cũ hơn"
                )}
              </button>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
