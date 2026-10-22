"use client";

import { useEffect, useRef, useState } from "react";
import type { DocumentSpec } from "../../editor/types";
import { useExportPng, type AssetLoader } from "../export";
import { useVersionHistory } from "../hooks/useVersionHistory";
import type { VersionAPI } from "../types";
import { versionAPI } from "../api";
import { createTimedRequest } from "@/lib/api/request";
import { VersionList } from "./VersionList";
import { VersionPreviewModal } from "./VersionPreviewModal";
import { versionCache } from "../cache";

export interface VersionHistoryPanelProps {
  projectId: string;
  userId?: string;
  artifactId?: string | null;
  sessionEpoch?: number;
  baseRevision?: number;
  api?: VersionAPI;
  pageSize?: number;
  isOpen?: boolean;
  onClose?: () => void;
  onRestore?: (revision: number) => void;
  onRestoreSuccess?: (newDoc: DocumentSpec) => void;
  onExport?: (revision: number) => Promise<void> | void;
  loadAsset?: AssetLoader;
  className?: string;
}

export function VersionHistoryPanel({
  projectId,
  userId = "",
  artifactId = null,
  sessionEpoch = 0,
  baseRevision,
  api,
  pageSize = 20,
  isOpen = true,
  onClose,
  onRestore,
  onRestoreSuccess,
  onExport,
  loadAsset,
  className = "",
}: VersionHistoryPanelProps) {
  const lifetime = useRef(0);
  const exporting = useRef(false);
  const [exportPending, setExportPending] = useState(false);
  const [exportFailure, setExportFailure] = useState<string | null>(null);
  const [exportScope, setExportScope] = useState({ projectId, userId, artifactId, sessionEpoch, api });
  if (exportScope.artifactId !== artifactId || exportScope.sessionEpoch !== sessionEpoch || exportScope.projectId !== projectId || exportScope.userId !== userId || exportScope.api !== api) {
    setExportScope({ projectId, userId, artifactId, sessionEpoch, api });
    setExportPending(false);
    setExportFailure(null);
  }
  useEffect(() => {
    const currentLifetime = lifetime;
    exporting.current = false;
    return () => { ++currentLifetime.current; };
  }, [projectId, userId, artifactId, sessionEpoch, api]);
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
    artifactId,
    sessionEpoch,
    api,
    pageSize,
  });

  const { exportPng, isExporting, exportError, clearExportError } = useExportPng({
    projectId,
    loadAsset,
  });

  if (!isOpen) return null;

  const effectiveBaseRevision =
    baseRevision ?? (versions.length > 0 ? versions[0].revision : 1);
  const isCurrentSession = () => versionCache.isCurrent({ userId, projectId, artifactId, sessionEpoch });

  const handleRestore = async (sourceRevision: number) => {
    const scope = lifetime.current;
    try {
      const newDoc = await restore(sourceRevision, effectiveBaseRevision);
      if (scope !== lifetime.current || !isCurrentSession()) return;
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

  const handleExport = async (revision: number) => {
    if (exporting.current || !isCurrentSession()) return;
    const scope = lifetime.current;
    const isCurrent = () => scope === lifetime.current && isCurrentSession();
    exporting.current = true;
    setExportPending(true);
    setExportFailure(null);
    clearExportError();
    try {
      if (onExport) {
        await onExport(revision);
        return;
      }

      let targetSpec = previewSpec;
      if (!targetSpec || targetSpec.revision !== revision) {
        const request = createTimedRequest();
        try {
          targetSpec = await (api ?? versionAPI).get(projectId, revision, request.signal);
          request.signal.throwIfAborted();
        } finally { request.finish(); }
      }
      if (!isCurrent()) return;
      await exportPng(targetSpec, false);
    } catch (error) {
      if (isCurrent()) setExportFailure(error instanceof Error ? error.message : "Không thể xuất ảnh PNG. Vui lòng thử lại.");
    } finally {
      if (isCurrent()) { exporting.current = false; setExportPending(false); }
    }
  };

  const clearExportFailure = () => { setExportFailure(null); clearExportError(); };
  const handleClosePreview = () => {
    clearExportFailure();
    closePreview();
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
        onClose={handleClosePreview}
        onRestore={handleRestore}
        onExport={handleExport}
        isExporting={isExporting || exportPending}
        exportError={exportFailure ?? exportError}
        onClearExportError={clearExportFailure}
      />
    </aside>
  );
}
