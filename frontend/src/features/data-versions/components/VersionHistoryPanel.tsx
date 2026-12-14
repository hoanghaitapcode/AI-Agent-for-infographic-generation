"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import type { DocumentSpec } from "../../editor/types";
import type { CommitNotification } from "../../editor/persistence";
import { downloadBlob, printableDocument, useExportPng, type AssetLoader } from "../export";
import { useVersionHistory } from "../hooks/useVersionHistory";
import { versionErrorKind } from "../errors";
import type { VersionAPI } from "../types";
import { VersionList } from "./VersionList";
import { VersionPreviewModal } from "./VersionPreviewModal";
import { versionCache } from "../cache";

export interface VersionHistoryPanelProps {
  projectId: string;
  userId?: string;
  artifactId?: string | null;
  documentId?: string;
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
  /** The containing editor invalidates this scope on every persistence commit. */
  historyInvalidatedByCommit?: boolean;
  storeError?: string | null;
  storeErrorStatus?: number;
  storeCurrentRevision?: number | null;
}

const errorCodeFromStatus = (status?: number) =>
  status === 409
    ? "revision_conflict"
    : status === 422
    ? "invalid_document"
    : status === 401
    ? "unauthenticated"
    : "failed";

export function VersionHistoryPanel({
  projectId,
  userId = "",
  artifactId = null,
  documentId,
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
  historyInvalidatedByCommit = false,
  storeError,
  storeErrorStatus,
  storeCurrentRevision,
}: VersionHistoryPanelProps) {
  const t = useTranslations("versionHistory");
  const lifetime = useRef(0);
  const exporting = useRef(false);
  const [exportPending, setExportPending] = useState(false);
  const [exportFailure, setExportFailure] = useState<string | null>(null);
  const [exportFailureCode, setExportFailureCode] = useState<string | null>(null);
  const [panelRestoring, setPanelRestoring] = useState(false);
  const [panelRestoreError, setPanelRestoreError] = useState<string | null>(null);
  const [panelRestoreErrorCode, setPanelRestoreErrorCode] = useState<string | null>(null);
  const [exportScope, setExportScope] = useState({ projectId, userId, artifactId, sessionEpoch, api });
  if (exportScope.artifactId !== artifactId || exportScope.sessionEpoch !== sessionEpoch || exportScope.projectId !== projectId || exportScope.userId !== userId || exportScope.api !== api) {
    setExportScope({ projectId, userId, artifactId, sessionEpoch, api });
    setExportPending(false);
    setExportFailure(null);
    setExportFailureCode(null);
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
    previewErrorCode,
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
    documentId,
    sessionEpoch,
    api,
    pageSize,
  });

  useEffect(() => {
    if (!subscribeCommit || historyInvalidatedByCommit) return;
    return subscribeCommit(() => {
      versionCache.invalidateList({ userId, projectId, artifactId, sessionEpoch });
    });
  }, [subscribeCommit, historyInvalidatedByCommit, userId, projectId, artifactId, sessionEpoch]);

  const { exportPng, isExporting, exportError, clearExportError } = useExportPng({
    projectId: artifactId ?? projectId,
    loadAsset,
    autoDownload: false,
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
          // A persistence commit already invalidated this scope. Standalone
          // restore adapters without commit notifications still need a read.
          if (!historyInvalidatedByCommit && !subscribeCommit) await refresh();
        } else {
          if (result.reason === "confirmation_required") {
            return;
          }
          const code = errorCodeFromStatus(storeErrorStatus);
          setPanelRestoreError(storeError || t("errors.restoreFailed"));
          setPanelRestoreErrorCode(code);
        }
      } catch (err: unknown) {
        if (scope !== lifetime.current) return;
        const code =
          err && typeof err === "object" && "code" in err
            ? String((err as { code: unknown }).code)
            : "failed";
        setPanelRestoreError(err instanceof Error ? err.message : t("errors.restoreFailed"));
        setPanelRestoreErrorCode(code);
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
    setExportFailureCode(null);
    clearExportError();
    try {
      if (onExport) {
        await onExport(revision);
        return;
      }

      if (!previewSpec || previewSpec.revision !== revision) return;
      const result = await exportPng(printableDocument(previewSpec));
      if (isCurrent()) downloadBlob(result.blob, result.filename);
    } catch (error) {
      if (isCurrent()) {
        const code =
          error && typeof error === "object" && "code" in error
            ? String((error as { code: unknown }).code)
            : "export_failed";
        setExportFailure(error instanceof Error ? error.message : t("panel.exportFallback"));
        setExportFailureCode(code);
      }
    } finally {
      if (isCurrent()) { exporting.current = false; setExportPending(false); }
    }
  };

  const clearExportFailure = () => { setExportFailure(null); setExportFailureCode(null); clearExportError(); };
  const handleClosePreview = () => {
    clearExportFailure();
    closePreview();
  };

  const listError =
    errorCode === "unauthenticated"
      ? t("sessionRequired")
      : error
      ? t(`errors.${versionErrorKind(errorCode)}`)
      : null;

  return (
    <aside
      aria-label={t("panel.landmarkAria")}
      className={`flex min-w-0 flex-col rounded-lg border border-border bg-card p-3 text-card-foreground ${className}`}
    >
      {/* Top panel bar */}
      {onClose && <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-bold text-foreground">
            {t("panel.title")}
          </span>
          <button
            type="button"
            onClick={onClose}
            aria-label={t("panel.closeAria")}
            className="p-1 rounded-md text-muted-foreground hover:text-foreground hover:bg-accent"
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
      </div>}

      {/* Main List */}
      <div className="min-w-0 flex-1">
        <VersionList
          versions={versions}
          loading={loading}
          loadingMore={loadingMore}
          hasMore={hasMore}
          error={listError}
          selectedRevision={selectedRevision}
          onPreview={selectRevision}
          onLoadMore={loadMore}
          onRefresh={refresh}
        />
      </div>

      {/* Snapshot Preview Modal */}
      <VersionPreviewModal
        key={JSON.stringify([userId, projectId, artifactId, sessionEpoch, selectedRevision])}
        revision={selectedRevision}
        baseRevision={effectiveBaseRevision}
        spec={previewSpec}
        loading={loadingPreview}
        error={previewError}
        errorCode={previewErrorCode}
        isRestoring={restoreAction ? panelRestoring : isRestoring}
        restoreError={restoreAction ? (panelRestoreError || storeError) : restoreError}
        restoreErrorCode={
          restoreAction
            ? panelRestoreErrorCode || errorCodeFromStatus(storeErrorStatus)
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
        exportErrorCode={exportFailureCode}
        onClearExportError={clearExportFailure}
      />
    </aside>
  );
}
