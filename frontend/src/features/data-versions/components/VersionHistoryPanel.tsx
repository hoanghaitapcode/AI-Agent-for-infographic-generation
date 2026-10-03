"use client";

import type { DocumentSpec } from "../../editor/types";
import { useVersionHistory } from "../hooks/useVersionHistory";
import type { VersionAPI } from "../types";
import { VersionList } from "./VersionList";
import { VersionPreviewModal } from "./VersionPreviewModal";

export interface VersionHistoryPanelProps {
  projectId: string;
  userId?: string;
  baseRevision?: number;
  api?: VersionAPI;
  pageSize?: number;
  isOpen?: boolean;
  onClose?: () => void;
  onRestore?: (revision: number) => void;
  onRestoreSuccess?: (newDoc: DocumentSpec) => void;
  className?: string;
}

export function VersionHistoryPanel({
  projectId,
  userId = "default-user",
  baseRevision,
  api,
  pageSize = 20,
  isOpen = true,
  onClose,
  onRestore,
  onRestoreSuccess,
  className = "",
}: VersionHistoryPanelProps) {
  const {
    versions,
    loading,
    loadingMore,
    hasMore,
    error,
    selectedRevision,
    previewSpec,
    loadingPreview,
    previewError,
    isRestoring,
    restoreError,
    restoreErrorCode,
    clearRestoreError,
    loadMore,
    refresh,
    selectRevision,
    closePreview,
    restore,
  } = useVersionHistory({
    projectId,
    userId,
    api,
    pageSize,
  });

  if (!isOpen) return null;

  const effectiveBaseRevision =
    baseRevision ?? (versions.length > 0 ? versions[0].revision : 1);

  const handleRestore = async (sourceRevision: number) => {
    try {
      const newDoc = await restore(sourceRevision, effectiveBaseRevision);
      if (onRestoreSuccess) {
        onRestoreSuccess(newDoc);
      }
      if (onRestore) {
        onRestore(sourceRevision);
      }
      closePreview();
    } catch {
      // Error is tracked in hook state and displayed inside VersionPreviewModal
    }
  };

  return (
    <aside
      aria-label="Bảng lịch sử phiên bản"
      className={`flex flex-col bg-white border border-slate-200 rounded-xl p-4 shadow-sm ${className}`}
    >
      {/* Top panel bar */}
      <div className="flex items-center justify-between mb-3">
        <div className="flex items-center gap-2">
          <span className="text-lg">🕒</span>
          <span className="font-bold text-slate-800 text-sm">
            Quản lý lịch sử
          </span>
        </div>
        {onClose && (
          <button
            type="button"
            onClick={onClose}
            aria-label="Đóng bảng lịch sử"
            className="p-1 rounded-md text-slate-400 hover:text-slate-600 hover:bg-slate-100"
          >
            <svg
              className="w-4 h-4"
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
        )}
      </div>

      {/* Main List */}
      <div className="flex-1 overflow-hidden">
        <VersionList
          versions={versions}
          loading={loading}
          loadingMore={loadingMore}
          hasMore={hasMore}
          error={error}
          selectedRevision={selectedRevision}
          onPreview={selectRevision}
          onLoadMore={loadMore}
          onRefresh={refresh}
        />
      </div>

      {/* Snapshot Preview Modal */}
      <VersionPreviewModal
        revision={selectedRevision}
        baseRevision={effectiveBaseRevision}
        spec={previewSpec}
        loading={loadingPreview}
        error={previewError}
        isRestoring={isRestoring}
        restoreError={restoreError}
        restoreErrorCode={restoreErrorCode}
        onClearRestoreError={clearRestoreError}
        onClose={closePreview}
        onRestore={handleRestore}
      />
    </aside>
  );
}
