"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import type { DocumentSpec } from "../../editor/types";
import type { CommitNotification } from "../../editor/persistence";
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
  restoreAction?: (
    sourceRevision: number,
    options?: { discardDraft?: boolean }
  ) => Promise<{ ok: boolean; revision?: number; reason?: "busy" | "confirmation_required" | "failed" | "stale_scope" }>;
  isDirty?: boolean;
  subscribeCommit?: (listener: (notification: CommitNotification) => void) => () => void;
  storeError?: string | null;
  storeErrorStatus?: number;
  storeCurrentRevision?: number | null;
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
  restoreAction,
  isDirty = false,
  subscribeCommit,
  storeError,
  storeErrorStatus,
  storeCurrentRevision,
}: VersionHistoryPanelProps) {
  const t = useTranslations("versionHistory");
  const lifetime = useRef(0);
  const exporting = useRef(false);
  const [exportPending, setExportPending] = useState(false);
  const [exportFailure, setExportFailure] = useState<string | null>(null);
  const [panelRestoring, setPanelRestoring] = useState(false);
  const [panelRestoreError, setPanelRestoreError] = useState<string | null>(null);
  const [panelRestoreErrorCode, setPanelRestoreErrorCode] = useState<string | null>(null);
  const [exportScope, setExportScope] = useState({ projectId, userId, artifactId, sessionEpoch, api });
  if (exportScope.artifactId !== artifactId || exportScope.sessionEpoch !== sessionEpoch || exportScope.projectId !== projectId || exportScope.userId !== userId || exportScope.api !== api) {
    setExportScope({ projectId, userId, artifactId, sessionEpoch, api });
    setExportPending(false);
    setExportFailure(null);
    setPanelRestoring(false);
    setPanelRestoreError(null);
    setPanelRestoreErrorCode(null);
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
    errorCode,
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

  useEffect(() => {
    if (!subscribeCommit) return;
    return subscribeCommit(() => {
      void refresh();
    });
  }, [subscribeCommit, refresh]);

  const { exportPng, isExporting, exportError, clearExportError } = useExportPng({
    projectId,
    loadAsset,
  });

  if (!isOpen) return null;

  const effectiveBaseRevision =
    baseRevision ?? (versions.length > 0 ? versions[0].revision : 1);
  const isCurrentSession = () => versionCache.isCurrent({ userId, projectId, artifactId, sessionEpoch });

  const handleRestore = async (sourceRevision: number, options?: { discardDraft?: boolean }) => {
    const scope = lifetime.current;
    clearRestoreError();
    setPanelRestoreError(null);
    setPanelRestoreErrorCode(null);

    if (restoreAction) {
      setPanelRestoring(true);
      try {
        const result = await restoreAction(sourceRevision, options);
        if (scope !== lifetime.current) return;
        if (result.ok) {
          if (onRestore) {
            onRestore(sourceRevision);
          }
          closePreview();
          await refresh();
        } else {
          if (result.reason === "confirmation_required") {
            return;
          }
          const msg = storeError || "Khôi phục phiên bản thất bại. Vui lòng thử lại.";
          const code =
            storeErrorStatus === 409
              ? "revision_conflict"
              : storeErrorStatus === 422
              ? "invalid_document"
              : storeErrorStatus === 401
              ? "unauthenticated"
              : "failed";
          setPanelRestoreError(msg);
          setPanelRestoreErrorCode(code);
        }
      } catch (err: unknown) {
        if (scope !== lifetime.current) return;
        const msg = err instanceof Error ? err.message : "Khôi phục phiên bản thất bại. Vui lòng thử lại.";
        setPanelRestoreError(msg);
      } finally {
        if (scope === lifetime.current) {
          setPanelRestoring(false);
        }
      }
      return;
    }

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
          error={errorCode === "unauthenticated" ? t("sessionRequired") : error}
          selectedRevision={selectedRevision}
          onPreview={selectRevision}
          onLoadMore={loadMore}
          onRefresh={refresh}
        />
      </div>

      {/* Snapshot Preview Modal */}
      <VersionPreviewModal
        key={JSON.stringify([userId, projectId, artifactId, sessionEpoch])}
        revision={selectedRevision}
        baseRevision={effectiveBaseRevision}
        spec={previewSpec}
        loading={loadingPreview}
        error={previewError}
        isRestoring={restoreAction ? panelRestoring : isRestoring}
        restoreError={restoreAction ? (panelRestoreError || storeError) : restoreError}
        restoreErrorCode={
          restoreAction
            ? panelRestoreErrorCode ||
              (storeErrorStatus === 409
                ? "revision_conflict"
                : storeErrorStatus === 422
                ? "invalid_document"
                : storeErrorStatus === 401
                ? "unauthenticated"
                : null)
            : restoreErrorCode
        }
        currentRevision={storeCurrentRevision}
        isDirty={isDirty}
        onClearRestoreError={() => {
          clearRestoreError();
          setPanelRestoreError(null);
          setPanelRestoreErrorCode(null);
        }}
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
