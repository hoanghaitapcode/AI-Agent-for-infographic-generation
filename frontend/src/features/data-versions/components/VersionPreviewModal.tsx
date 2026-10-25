"use client";

import { useState } from "react";
import { useTranslations } from "next-intl";
import type { DocumentElement, DocumentSpec } from "../../editor/types";
import { hasRestoreGuidance, versionErrorKind } from "../errors";
import { useDialogA11y } from "@/components/hooks/useDialogA11y";

export interface VersionPreviewModalProps {
  revision: number | null;
  baseRevision?: number;
  spec: DocumentSpec | null;
  loading?: boolean;
  error?: string | null;
  errorCode?: string | null;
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
  exportErrorCode?: string | null;
  onClearExportError?: () => void;
}

export function VersionPreviewModal({
  revision,
  baseRevision,
  spec,
  loading = false,
  error = null,
  errorCode = null,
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
  exportErrorCode = null,
  onClearExportError,
}: VersionPreviewModalProps) {
  const t = useTranslations("versionHistory");
  const [confirmingRevision, setConfirmingRevision] = useState<number | null>(
    null
  );
  const confirmingRestore =
    revision !== null && confirmingRevision === revision;
  const dialogRef = useDialogA11y(revision !== null, onClose);

  if (revision === null) return null;

  const handleClose = () => {
    onClearExportError?.();
    onClose();
  };

  const nextRevision = (baseRevision ?? revision) + 1;
  const restoreKind = versionErrorKind(restoreErrorCode ?? "unknown");
  const previewKind = versionErrorKind(errorCode ?? "unknown");

  return (
    <div
      ref={dialogRef}
      role="dialog"
      aria-modal="true"
      aria-labelledby="preview-modal-title"
      tabIndex={-1}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
    >
      <div className="relative flex max-h-[90vh] w-full max-w-2xl flex-col rounded-xl border border-border bg-popover text-popover-foreground shadow-2xl">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-border px-6 py-4">
          <div className="flex min-w-0 items-center gap-3">
            <h2
              id="preview-modal-title"
              className="text-lg font-bold text-foreground truncate"
            >
              {t("preview.title", { n: revision })}
            </h2>
            <span className="shrink-0 rounded-full bg-secondary px-2.5 py-0.5 text-xs font-semibold text-secondary-foreground">
              {t("preview.readOnly")}
            </span>
          </div>
          <button
            type="button"
            onClick={handleClose}
            aria-label={t("preview.closeAria")}
            className="rounded-lg p-1.5 text-muted-foreground hover:bg-accent hover:text-foreground"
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
        <div className="bg-warning/10 border-b border-warning/40 px-6 py-3">
          <p className="text-xs text-foreground leading-relaxed">
            <span className="font-semibold">{t("preview.noticeLabel")}</span>{" "}
            {t("preview.notice")}
          </p>
        </div>

        {/* Body content */}
        <div className="flex-1 overflow-y-auto p-6 space-y-5">
          {loading && (
            <div className="flex flex-col items-center justify-center py-12 text-muted-foreground">
              <div className="h-8 w-8 animate-spin rounded-full border-4 border-primary border-t-transparent" />
              <p className="mt-3 text-sm">{t("preview.loading", { n: revision })}</p>
            </div>
          )}

          {error && (
            <div
              role="alert"
              className="rounded-lg border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive"
            >
              <p className="font-semibold">{t("preview.loadFailedLabel")}</p>
              <p className="mt-1 break-words">{t(`errors.${previewKind}`)}</p>
            </div>
          )}

          {exportError && (
            <div
              role="alert"
              className="rounded-lg border border-destructive/40 bg-destructive/10 p-3.5 text-xs text-destructive space-y-1"
            >
              <div className="flex items-center gap-1.5 font-bold">
                <span>{t("preview.exportFailedLabel")}</span>
                <span>{t(`errors.${versionErrorKind(exportErrorCode ?? "export_failed")}`)}</span>
              </div>
              <p className="leading-relaxed">{t("preview.exportFailedHelp")}</p>
            </div>
          )}

          {!loading && !error && spec && (
            <div className="space-y-4">
              {/* Document Metadata Summary */}
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs">
                <div className="p-3 rounded-lg bg-muted border border-border">
                  <span className="text-muted-foreground block">{t("preview.meta.revision")}</span>
                  <span className="font-semibold text-foreground text-sm">
                    r{spec.revision}
                  </span>
                </div>
                <div className="p-3 rounded-lg bg-muted border border-border">
                  <span className="text-muted-foreground block">{t("preview.meta.canvasSize")}</span>
                  <span className="font-semibold text-foreground text-sm">
                    {spec.canvas.width} × {spec.canvas.height}
                  </span>
                </div>
                <div className="p-3 rounded-lg bg-muted border border-border">
                  <span className="text-muted-foreground block">{t("preview.meta.background")}</span>
                  <div className="flex items-center gap-1.5 mt-0.5">
                    <span
                      className="inline-block h-4 w-4 rounded-sm border border-input"
                      style={{ backgroundColor: spec.canvas.backgroundColor }}
                    />
                    <span className="font-semibold text-foreground">
                      {spec.canvas.backgroundColor}
                    </span>
                  </div>
                </div>
                <div className="p-3 rounded-lg bg-muted border border-border">
                  <span className="text-muted-foreground block">{t("preview.meta.elements")}</span>
                  <span className="font-semibold text-foreground text-sm">
                    {t("preview.meta.layers", { count: spec.elements.length })}
                  </span>
                </div>
              </div>

              {/* Elements List Preview */}
              <div>
                <h3 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground mb-2">
                  {t("preview.layers.title")}
                </h3>
                <div className="space-y-2 max-h-60 overflow-y-auto pr-1">
                  {spec.elements.map((element: DocumentElement, idx) => (
                    <div
                      key={element.id || idx}
                      className="p-3 rounded-lg border border-border bg-muted/40 flex items-start justify-between gap-2 text-xs"
                    >
                      <div className="space-y-1 min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="px-1.5 py-0.5 rounded font-mono text-[10px] uppercase font-bold bg-secondary text-secondary-foreground">
                            {element.kind}
                          </span>
                          <span className="font-medium text-foreground">
                            {t("preview.layers.layerLabel", { n: idx + 1 })}
                          </span>
                        </div>
                        {element.kind === "text" && (
                          <p className="text-foreground italic font-serif truncate max-w-md">
                            &quot;{element.text}&quot;
                          </p>
                        )}
                        {element.kind === "shape" && (
                          <p className="text-muted-foreground break-words">
                            {t("preview.layers.shape", {
                              type: element.shapeType,
                              fill: element.style.fill,
                            })}
                          </p>
                        )}
                        {element.kind === "image" && (
                          <p className="text-muted-foreground break-words">
                            {t("preview.layers.image", {
                              fit: element.fit,
                              alt: element.altText || t("preview.layers.emptyAlt"),
                            })}
                          </p>
                        )}
                      </div>
                      <span className="text-muted-foreground font-mono text-[11px] shrink-0">
                        {element.frame.width}×{element.frame.height}
                      </span>
                    </div>
                  ))}
                  {spec.elements.length === 0 && (
                    <p className="text-xs text-muted-foreground italic py-2">
                      {t("preview.empty")}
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
            role="alertdialog"
            aria-label={t("preview.restoreConfirm.confirmAria")}
            aria-labelledby="restore-confirm-title"
            className="border-t border-warning/40 bg-warning/10 p-5 rounded-b-xl space-y-3"
          >
            <div className="flex items-start gap-3">
              <span className="text-xl shrink-0" aria-hidden="true">
                ⚠️
              </span>
              <div className="text-xs text-foreground space-y-1">
                <p id="restore-confirm-title" className="font-bold text-sm">
                  {t("preview.restoreConfirm.title", { n: revision })}
                </p>
                <p className="leading-relaxed">
                  {isDirty
                    ? t.rich("preview.restoreConfirm.dirty", {
                        revision,
                        nextRevision,
                        strong: (chunks) => <strong>{chunks}</strong>,
                      })
                    : t.rich("preview.restoreConfirm.clean", {
                        revision,
                        nextRevision,
                        strong: (chunks) => <strong>{chunks}</strong>,
                      })}
                </p>
              </div>
            </div>

            {restoreError && (
              <div
                role="alert"
                className="rounded-lg border border-destructive/40 bg-destructive/10 p-3 text-xs text-destructive space-y-1.5"
              >
                <div className="flex items-center gap-1.5 font-bold">
                  <span>{t("errors.label")}</span>
                  <span>{t(`errors.${restoreKind}`)}</span>
                </div>
                {hasRestoreGuidance(restoreKind) && (
                  <p className="font-medium bg-destructive/15 p-2 rounded border border-destructive/30 leading-relaxed">
                    <strong>{t("errors.guidance.title")}</strong>{" "}
                    <span>
                      {restoreKind === "revisionConflict"
                        ? t("errors.guidance.revisionConflict", {
                            revision: currentRevision ? ` (r${currentRevision})` : "",
                          })
                        : t(`errors.guidance.${restoreKind}`)}
                    </span>
                  </p>
                )}
              </div>
            )}

            <div className="flex flex-wrap items-center justify-end gap-2.5 pt-1">
              <button
                type="button"
                disabled={isRestoring}
                onClick={() => {
                  setConfirmingRevision(null);
                  onClearRestoreError?.();
                }}
                className="rounded-lg border border-input bg-background px-3.5 py-2 text-xs font-medium text-foreground shadow-xs hover:bg-accent transition-colors disabled:opacity-50"
              >
                {isDirty ? t("preview.restoreConfirm.keepDraft") : t("preview.restoreConfirm.cancel")}
              </button>
              <button
                type="button"
                disabled={isRestoring}
                onClick={() => onRestore?.(revision, { discardDraft: isDirty })}
                className="rounded-lg bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground shadow-xs hover:opacity-90 transition-opacity disabled:opacity-50 flex items-center gap-1.5"
              >
                {isRestoring ? (
                  <>
                    <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-primary-foreground border-t-transparent" />
                    {t("preview.restoreConfirm.restoring")}
                  </>
                ) : isDirty ? (
                  t("preview.restoreConfirm.replace")
                ) : (
                  t("preview.restoreConfirm.confirm")
                )}
              </button>
            </div>
          </div>
        ) : (
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-muted px-6 py-3 rounded-b-xl">
            <p className="text-xs text-muted-foreground break-words">
              {t("preview.footer.hint")}
            </p>
            <div className="flex flex-wrap items-center gap-3">
              {onExport && (
                <button
                  type="button"
                  disabled={isExporting || loading || !!error}
                  onClick={() => onExport(revision)}
                  className="rounded-lg border border-input bg-background px-3.5 py-2 text-xs font-semibold text-foreground shadow-xs hover:bg-accent transition-colors disabled:opacity-50 flex items-center gap-1.5"
                >
                  {isExporting ? (
                    <>
                      <span className="h-3.5 w-3.5 animate-spin rounded-full border-2 border-foreground border-t-transparent" />
                      {t("preview.footer.exporting")}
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
                      {t("preview.footer.export", { n: revision })}
                    </>
                  )}
                </button>
              )}
              {onRestore && (
                <button
                  type="button"
                  onClick={() => setConfirmingRevision(revision)}
                  className="rounded-lg bg-primary px-4 py-2 text-xs font-semibold text-primary-foreground shadow-sm hover:opacity-90 transition-opacity"
                >
                  {t("preview.footer.restore", { n: revision })}
                </button>
              )}
              <button
                type="button"
                onClick={handleClose}
                className="rounded-lg border border-input bg-background px-4 py-2 text-xs font-medium text-foreground shadow-xs hover:bg-accent transition-colors"
              >
                {t("preview.footer.close")}
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
