import { Download, LoaderCircle } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { printableDocument, useExportPng } from "@/features/data-versions/export";
import type { DocumentSpec } from "@/features/editor/types";
import styles from "./generation.module.css";

export function SavedDocumentExport({ document, disabled }: { document: DocumentSpec; disabled: boolean }) {
  const t = useTranslations("generation.savedExport");
  const { exportPng, isExporting, exportError } = useExportPng({ projectId: document.documentId });
  const printable = printableDocument(document);
  const hasEmptyFrames = printable !== document;

  async function download() {
    try {
      await exportPng(printable);
    } catch {
      // The export hook sets the inline error shown alongside the action.
    }
  }

  return <section className={styles.savedExport} aria-labelledby="saved-export-heading" aria-busy={isExporting}>
    <div>
      <h3 id="saved-export-heading">{t("title")}</h3>
      <p>{t("help", { revision: document.revision })}</p>
      {hasEmptyFrames && <p>{t("emptyFrames")}</p>}
    </div>
    <Button type="button" variant="outline" disabled={isExporting || disabled} onClick={download}>
      {isExporting ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <Download />}
      {t(isExporting ? "exporting" : "action")}
    </Button>
    {exportError && <p role="alert" className="text-destructive">{t("failed")}</p>}
  </section>;
}
