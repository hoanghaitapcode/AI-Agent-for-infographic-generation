"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { LoaderCircle, Pencil, Upload } from "lucide-react";
import { Button } from "@/components/ui/button";
import { limitPrompt, promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import type { ImageLayout, ImageVersion } from "@/features/images/api";
import { LayoutPicker } from "./LayoutPicker";
import { readImageDraft, selectionOf, type ImageDraft } from "./layoutPrompt";
import type { EditDraftSource, useImageEdit } from "./useImageEdit";
import styles from "./generation.module.css";

const MAX_IMAGE_BYTES = 8 * 1024 * 1024;

export function ImageEditForm({ edit, selectedVersion, versions, assetId, disabled, onViewResult, layouts, generatedAssetId, generatedDraft }: {
  layouts?: ImageLayout[];
  generatedAssetId?: string | null;
  generatedDraft?: ImageDraft;
  edit: ReturnType<typeof useImageEdit>;
  selectedVersion?: ImageVersion;
  versions: ImageVersion[];
  assetId?: string;
  disabled: boolean;
  onViewResult: () => void;
}) {
  const t = useTranslations("generation.imageEdit");
  const [pickedSource, setPickedSource] = useState<EditDraftSource>();
  const [pickedPrompt, setPickedPrompt] = useState<ImageDraft | null>(null);
  const [filePreview, setFilePreview] = useState<string>();
  const [fileError, setFileError] = useState<"fileTooLarge" | "invalidFile" | null>(null);
  const [confirmedNewEditForJob, setConfirmedNewEditForJob] = useState<string>();

  useEffect(() => () => {
    if (filePreview) URL.revokeObjectURL(filePreview);
  }, [filePreview]);

  const frozen = edit.attempt?.request;
  const sourceVersionId = frozen?.sourceVersionId ?? edit.job?.sourceVersionId;
  const sourceAssetId = frozen?.sourceAssetId ?? edit.job?.sourceAssetId;
  const source: EditDraftSource | undefined = (edit.pending || edit.error === "unconfirmed" ? undefined : pickedSource) ??
    (sourceVersionId ? { sourceVersionId } : sourceAssetId ? { sourceAssetId } : undefined);
  const previous = frozen ?? edit.job;
  const restored = readImageDraft({ prompt: previous?.prompt ?? "", ...selectionOf(previous ?? {}) });
  const draft = edit.pending || edit.error === "unconfirmed" ? restored : pickedPrompt ?? restored;
  const file = source && "file" in source ? source.file : undefined;
  const sourceVersion = source && "sourceVersionId" in source ? versions.find(version => version.versionId === source.sourceVersionId) : undefined;
  const previewAssetId = sourceVersion?.assetId ?? (source && "sourceAssetId" in source ? source.sourceAssetId : undefined) ??
    (source && "sourceVersionId" in source && edit.job?.sourceVersionId === source.sourceVersionId ? edit.job?.sourceAssetId : undefined);
  const previewUrl = file ? filePreview : previewAssetId ? `/api/v1/assets/${encodeURIComponent(previewAssetId)}` : undefined;
  const retrying = edit.error === "unconfirmed";
  const inherit = !draft.prompt && pickedPrompt === null && !retrying && !edit.pending &&
    previewAssetId && previewAssetId === generatedAssetId;
  const imageDraft = inherit && generatedDraft ? { prompt: "", ...selectionOf(readImageDraft(generatedDraft)) } : draft;
  const { prompt } = imageDraft;
  const uncertainJobId = edit.unknownJob?.jobId;
  const startsAnotherPaidEdit = Boolean(uncertainJobId && !retrying);
  const locked = Boolean(edit.busy || edit.pending || retrying);
  const canSubmit = !disabled && !edit.busy && !edit.pending && !fileError &&
    (!startsAnotherPaidEdit || confirmedNewEditForJob === uncertainJobId) &&
    (retrying || (source && prompt.trim() && promptLength(prompt) <= PROMPT_MAX_LENGTH));
  const progress = edit.busy === "checking" ? undefined : edit.busy ??
    (edit.pending && edit.error !== "statusFailed" ? "running" : undefined);

  return <section className={styles.imageEdit} aria-labelledby="image-edit-heading">
    <div className={styles.historyHeader}><h3 id="image-edit-heading">{t("title")}</h3><span className={styles.fieldHelp}>{t("defaultProvider")}</span></div>
    <form onSubmit={event => {
      event.preventDefault();
      if (!canSubmit) return;
      const confirmation = confirmedNewEditForJob;
      setConfirmedNewEditForJob(undefined);
      void edit.submit(source, prompt, confirmation, selectionOf(imageDraft));
    }}>
      <div className={styles.imageEditActions}>
        <label htmlFor="image-edit-file" className={styles.inputLabel}><Upload size={14} />{t("upload")}</label>
        <input id="image-edit-file" type="file" accept="image/png,image/jpeg" aria-describedby="image-edit-file-help" disabled={disabled || locked} onChange={event => {
          const next = event.target.files?.[0];
          if (!next) return;
          event.target.value = "";
          if (next.size > MAX_IMAGE_BYTES) { setFileError("fileTooLarge"); return; }
          if (!next.size || (next.type && !["image/png", "image/jpeg"].includes(next.type))) { setFileError("invalidFile"); return; }
          setFileError(null);
          setPickedSource({ file: next });
          setFilePreview(URL.createObjectURL(next));
        }} />
        {(selectedVersion || assetId) && <Button type="button" size="sm" variant="outline" disabled={disabled || locked} onClick={() => {
          setFileError(null);
          setFilePreview(undefined);
          if (selectedVersion) setPickedSource({ sourceVersionId: selectedVersion.versionId });
          else if (assetId) setPickedSource({ sourceAssetId: assetId });
        }}><Pencil />{t("fromPreview")}</Button>}
      </div>
      <p id="image-edit-file-help" className={styles.fieldHelp}>{t("uploadHelp")}</p>
      {fileError && <p className={styles.error} role="alert">{t(fileError)}</p>}
      {source && <div className={styles.imageEditSource}>
        {/* Local uploads and authenticated assets cannot use this application's image optimizer. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        {previewUrl && <img src={previewUrl} alt="" width={54} height={54} />}
        <span>{t("source")} <strong>{file?.name ?? (sourceVersion ? t("sourceVersion", { number: sourceVersion.versionNumber }) : t("selectedImage"))}</strong></span>
      </div>}
      {source && <div className={styles.imageEditPrompt}>
        <label htmlFor="image-edit-prompt" className={styles.inputLabel}>{t("promptLabel")}</label>
        <textarea id="image-edit-prompt" rows={3} placeholder={t("promptPlaceholder")} value={prompt}
          disabled={disabled || locked} onChange={event => setPickedPrompt({ ...imageDraft, prompt: limitPrompt(event.target.value) })} />
        <LayoutPicker layouts={layouts} draft={imageDraft} disabled={disabled || locked} onChange={setPickedPrompt} />
      </div>}
      {progress && <p className={styles.fieldHelp} role="status"><LoaderCircle size={15} className="inline animate-spin motion-reduce:animate-none" /> {t(progress)}</p>}
      {edit.error && <p className={styles.error} role="alert">{t(edit.error)}</p>}
      {(startsAnotherPaidEdit || edit.error === "statusFailed" || edit.error === "lookupFailed") &&
        <Button type="button" size="sm" variant="outline" disabled={Boolean(edit.busy)} onClick={() => {
          setConfirmedNewEditForJob(undefined);
          void edit.retryStatus();
        }}>{t("checkStatus")}</Button>}
      {(edit.job?.status === "failed" || edit.job?.status === "cancelled") &&
        <p className={styles.error} role="alert">{t(edit.job.errorCode === "provider_outcome_unknown" ? "outcomeUnknown" : "editFailed")}</p>}
      {startsAnotherPaidEdit && <label className={styles.imageEditActions}>
        <input type="checkbox" checked={confirmedNewEditForJob === uncertainJobId} disabled={disabled || locked}
          onChange={event => setConfirmedNewEditForJob(event.target.checked ? uncertainJobId : undefined)} />
        {t("confirmNewCharge")}
      </label>}
      {(source || retrying) && <Button type="submit" size="sm" disabled={!canSubmit}>
        {retrying ? t("retryRequest") : startsAnotherPaidEdit ? t("submitNewEdit") : t("submit")}
      </Button>}
      {edit.job?.status === "succeeded" && edit.job.resultAssetId && <div className={styles.imageEditActions}>
        <span className={styles.fieldHelp} role="status">{t("succeeded")}</span>
        <Button type="button" size="sm" variant="outline" onClick={onViewResult}>{t("viewResult")}</Button>
      </div>}
    </form>
  </section>;
}
