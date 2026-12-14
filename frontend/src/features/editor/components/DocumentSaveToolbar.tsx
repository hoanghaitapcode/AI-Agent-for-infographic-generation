"use client";

import { useTranslations } from "next-intl";

import { useId, useState } from "react";
import type { DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import { SaveDocumentButton } from "./SaveDocumentButton";
import { SaveStatus } from "./SaveStatus";
import styles from "../editor.module.css";

export function DocumentSaveToolbar({ persistence }: { persistence: DocumentPersistenceControls }) {
  const t = useTranslations();
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const descriptionId = useId();
  const busy = persistence.phase === "saving" || persistence.phase === "loading";
  const reload = async () => { setConfirmDiscard(false); await persistence.reload(true); };
  return <section aria-label={t("editor.saveDocument")} className={`${styles.saveToolbar} space-y-3 rounded-xl border border-border bg-card p-4`}>
    <div className="flex flex-wrap items-center justify-between gap-3">
      <SaveStatus state={persistence} />
      <div className="flex items-center gap-2">
        <button type="button" disabled={busy} className="min-h-11 rounded-lg border border-input px-3 py-2 text-sm disabled:opacity-50"
          onClick={() => { if (persistence.dirty) setConfirmDiscard(true); else void persistence.reload(); }}>
          {t("editor.reload")}
        </button>
        <SaveDocumentButton canSave={persistence.canSave} saving={persistence.phase === "saving"} onSave={persistence.save} />
      </div>
    </div>
    {persistence.currentRevision !== null && <p className="text-sm text-warning">
      {t("editor.serverRevision", { revision: persistence.currentRevision })}
    </p>}
    {confirmDiscard && <div role="alertdialog" aria-label={t("editor.discardTitle")} aria-describedby={descriptionId}
      className="rounded-lg border border-warning/30 bg-warning/10 p-3">
      <p id={descriptionId} className="text-sm text-warning">{t("editor.discardNotice")}</p>
      <div className="mt-3 flex gap-3">
        <button type="button" autoFocus disabled={busy} onClick={() => setConfirmDiscard(false)} className="rounded border px-3 py-2 text-sm">{t("editor.keepDraft")}</button>
        <button type="button" disabled={busy} onClick={() => { void reload(); }} className="rounded bg-primary px-3 py-2 text-sm text-primary-foreground">{t("editor.discardReload")}</button>
      </div>
    </div>}
  </section>;
}
