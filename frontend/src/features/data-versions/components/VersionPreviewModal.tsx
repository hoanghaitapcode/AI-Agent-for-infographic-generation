"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { AlertTriangle, Download, LoaderCircle } from "lucide-react";
import { DocumentPreview } from "@/components/common/DocumentPreview";
import { Modal } from "@/components/common/Modal";
import { Button } from "@/components/ui/button";
import type { DocumentSpec } from "../../editor/types";
import { hasRestoreGuidance, versionErrorKind } from "../errors";
import styles from "./history.module.css";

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
  revision, baseRevision, spec, loading = false, error, errorCode,
  isRestoring = false, restoreError, restoreErrorCode, currentRevision, isDirty = false, onClearRestoreError,
  onClose, onRestore, onExport, isExporting = false, exportError, exportErrorCode, onClearExportError,
}: VersionPreviewModalProps) {
  const t = useTranslations("versionHistory");
  const [confirmingRevision, setConfirmingRevision] = useState<number | null>(null);
  const confirming = revision !== null && confirmingRevision === revision;
  const lastConfirming = useRef(false);
  const cancelButton = useRef<HTMLButtonElement>(null);
  const restoreButton = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (confirming !== lastConfirming.current) {
      (confirming ? cancelButton : restoreButton).current?.focus();
      lastConfirming.current = confirming;
    }
  }, [confirming]);
  if (revision === null) return null;
  const ready = !loading && !error && spec?.revision === revision;
  const restoreKind = versionErrorKind(restoreErrorCode ?? "unknown");

  function close() {
    setConfirmingRevision(null);
    onClearRestoreError?.();
    onClearExportError?.();
    onClose();
  }

  function cancelRestore() {
    setConfirmingRevision(null);
    onClearRestoreError?.();
  }

  return <Modal open onOpenChange={open => { if (!open) close(); }}
    title={t("preview.title", { n: revision })} description={t("preview.notice")} busy={isRestoring}
    footer={confirming ? <div className={styles.actions}>
      <Button key="restore-cancel" ref={cancelButton} type="button" variant="outline" disabled={isRestoring} onClick={cancelRestore}>
        {t(isDirty ? "preview.restoreConfirm.keepDraft" : "preview.restoreConfirm.cancel")}
      </Button>
      <Button key="restore-confirm" type="button" className={styles.primary} disabled={isRestoring} onClick={() => onRestore?.(revision, { discardDraft: isDirty })}>
        {t(isRestoring ? "preview.restoreConfirm.restoring" : isDirty ? "preview.restoreConfirm.replace" : "preview.restoreConfirm.confirm")}
      </Button>
    </div> : <div className={styles.actions}>
      <Button key="preview-close" type="button" variant="ghost" onClick={close}>{t("preview.footer.close")}</Button>
      {onExport && <Button key="preview-export" type="button" variant="outline" disabled={!ready || isExporting} onClick={() => onExport(revision)}>
        {isExporting ? <LoaderCircle className="animate-spin motion-reduce:animate-none" aria-hidden="true" /> : <Download aria-hidden="true" />}
        {isExporting ? t("preview.footer.exporting") : t("preview.footer.export", { n: revision })}
      </Button>}
      {onRestore && <Button key="preview-restore" ref={restoreButton} type="button" className={styles.primary} disabled={!ready} onClick={() => setConfirmingRevision(revision)}>
        {t("preview.footer.restore", { n: revision })}
      </Button>}
    </div>}>
    <div className={styles.body}>
      {confirming ? <>
        <section className={styles.restoreSummary} aria-labelledby="restore-confirm-title">
          <AlertTriangle size={18} aria-hidden="true" />
          <div>
            <h3 id="restore-confirm-title">{t("preview.restoreConfirm.title", { n: revision })}</h3>
            <p>{t.rich(isDirty ? "preview.restoreConfirm.dirty" : "preview.restoreConfirm.clean", {
              revision, nextRevision: (baseRevision ?? revision) + 1, strong: chunks => <strong>{chunks}</strong>,
            })}</p>
          </div>
        </section>
        {restoreError && <div role="alert" className={styles.error}>
          <strong>{t("errors.label")}</strong> {t(`errors.${restoreKind}`)}
          {hasRestoreGuidance(restoreKind) && <p>{restoreKind === "revisionConflict"
            ? t("errors.guidance.revisionConflict", { revision: currentRevision ? ` (r${currentRevision})` : "" })
            : t(`errors.guidance.${restoreKind}`)}</p>}
        </div>}
      </> : <>
        {loading && <p role="status">{t("preview.loading", { n: revision })}</p>}
        {error && <p role="alert" className={styles.error}><strong>{t("preview.loadFailedLabel")}</strong> {t(`errors.${versionErrorKind(errorCode ?? "unknown")}`)}</p>}
        {exportError && <div role="alert" className={styles.error}>
          <strong>{t("preview.exportFailedLabel")}</strong> {t(`errors.${versionErrorKind(exportErrorCode ?? "export_failed")}`)}
          <p>{t("preview.exportFailedHelp")}</p>
        </div>}
        {ready && spec && <>
          <div className={styles.artboard}><DocumentPreview spec={spec} label={t("preview.title", { n: revision })} /></div>
          <div className={styles.metadata}>
            <span className={styles.readOnly}>{t("preview.readOnly")}</span>
            <span>{spec.canvas.width} × {spec.canvas.height}</span>
            <span>{t("preview.meta.layers", { count: spec.elements.length })}</span>
          </div>
          {spec.elements.length ? <details className={styles.layerDetails}>
            <summary>{t("preview.layers.title")}</summary>
            <ol>{spec.elements.map(element => <li key={element.id}>
              <span>{t(`preview.layers.kind.${element.kind}`)}</span>
              {element.kind === "text" && <p>&quot;{element.text}&quot;</p>}
              {element.kind === "shape" && <p>{t("preview.layers.shape", {
                type: t(`preview.layers.shapeType.${element.shapeType}`), fill: element.style.fill,
              })}</p>}
              {element.kind === "image" && <p>{element.altText || t("preview.layers.emptyAlt")}</p>}
            </li>)}</ol>
          </details> : <p>{t("preview.empty")}</p>}
        </>}
      </>}
    </div>
  </Modal>;
}
