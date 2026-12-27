"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { ArrowRight, Check, Download, LoaderCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/common/Modal";
import { useToast } from "@/components/ui/toast";
import { createTimedRequest } from "@/lib/api/request";
import type { JobStatusResponse } from "@/features/images/api";
import { ApprovedTranscript, useApprovedCopy } from "./ApprovedTranscript";
import styles from "./generation.module.css";

export function GeneratedResult({ currentJob, historyJobId, historyVersion, vi=false, assetId, applied, canApply, showApply = true, busy, applyError, onApply, onReloadDocument }: {
  currentJob?: JobStatusResponse; historyJobId?:string; historyVersion?:string; vi?:boolean;
  assetId: string; applied: boolean; canApply: boolean; busy: boolean; applyError?: string; onApply: () => Promise<boolean>;
  showApply?: boolean;
  onReloadDocument?: () => Promise<boolean>;
}) {
  const approved = useApprovedCopy(assetId,currentJob,historyJobId,historyVersion);
  const t = useTranslations("generation");
  const notify = useToast();
  const [preview, setPreview] = useState<{ url: string; extension: string } | null>(null);
  const [imageReady, setImageReady] = useState(false);
  const [failed, setFailed] = useState(false);
  const [retry, setRetry] = useState(0);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [scope, setScope] = useState({ assetId, retry });
  if (scope.assetId !== assetId || scope.retry !== retry) {
    setScope({ assetId, retry }); setPreview(null); setImageReady(false); setFailed(false); setConfirmOpen(false);
  }

  useEffect(() => {
    const request = createTimedRequest();
    let active = true;
    let objectUrl: string | undefined;
    async function loadImage() {
      try {
        const response = await fetch(`/api/v1/assets/${encodeURIComponent(assetId)}`, { credentials: "same-origin", cache: "no-store", signal: request.signal });
        if (!response.ok) throw new Error("Cannot load asset");
        const blob = await response.blob();
        if (!["image/png", "image/jpeg"].includes(blob.type) || !blob.size) throw new Error("Invalid image");
        if (!active) return;
        request.signal.throwIfAborted();
        objectUrl = URL.createObjectURL(blob);
        setPreview({ url: objectUrl, extension: blob.type === "image/jpeg" ? "jpg" : "png" });
      } catch { if (active) setFailed(true); }
      finally { request.finish(); }
    }
    void loadImage();
    return () => { active = false; request.cancel(); if (objectUrl) URL.revokeObjectURL(objectUrl); };
  }, [assetId, retry]);

  return <div className="space-y-4">
    <div className="flex min-h-64 items-center justify-center overflow-hidden rounded-xl border border-border bg-muted p-3">
      {failed ? <div className="p-4 text-center"><p role="alert" className="text-sm text-destructive">{t("imageLoadFailed")}</p><Button variant="outline" className="mt-4" onClick={() => setRetry(value => value + 1)}>{t("retry")}</Button></div>
        // Authenticated blob URLs have no intrinsic dimensions available before loading.
        // eslint-disable-next-line @next/next/no-img-element
        : preview ? <img src={preview.url} alt={approved?.title ?? t("resultAlt")} className="max-h-[32rem] max-w-full rounded-lg object-contain" onLoad={() => setImageReady(true)} onError={() => { setFailed(true); setImageReady(false); }} />
          : <span role="status" className="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle className="size-5 animate-spin motion-reduce:animate-none" />{t("loadingImage")}</span>}
    </div>
    <div className={styles.previewActions}>
      {showApply && applied && <span role="status" className={styles.applied}><Check size={16} />{t("applied")}</span>}
      {showApply && !applied && <Button onClick={() => setConfirmOpen(true)} disabled={busy || !canApply || !imageReady || failed}><ArrowRight />{t("apply")}</Button>}
      {imageReady && preview && !failed && <Button asChild variant="outline"><a href={preview.url} download={`infocraft-${assetId}.${preview.extension}`}
        onClick={() => notify({ id: "generation-download", kind: "success", message: "generation.downloadStarted" })}><Download />{t("downloadImage", { format: preview.extension.toUpperCase() })}</a></Button>}
    </div>
    {approved && <ApprovedTranscript copy={approved} vi={vi} />}
    <Modal open={showApply && confirmOpen} onOpenChange={setConfirmOpen} title={t("confirmTitle")} description={t("confirmDescription")} busy={busy}>
      {applyError && <p role="alert" className="mt-4 text-sm text-destructive">{applyError}</p>}
      <div className="mt-6 flex flex-wrap justify-end gap-3"><Button variant="outline" disabled={busy} onClick={() => setConfirmOpen(false)}>{t("cancel")}</Button>
        {onReloadDocument
          ? <Button disabled={busy} onClick={async () => { if (await onReloadDocument()) setConfirmOpen(false); }}>{t("imageHistory.reloadDocument")}</Button>
          : <Button disabled={busy} onClick={async () => { if (await onApply()) setConfirmOpen(false); }}>{busy && <LoaderCircle className="animate-spin motion-reduce:animate-none" />}{busy ? t("applying") : t("confirmApply")}</Button>}
      </div>
    </Modal>
    {showApply && !canApply && !applied && <p className="text-xs leading-6 text-muted-foreground">{t("reselectTarget")}</p>}
  </div>;
}
