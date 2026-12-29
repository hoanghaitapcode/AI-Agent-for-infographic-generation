"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useLocale, useTranslations } from "next-intl";
import { LoaderCircle, Pencil, Upload } from "lucide-react";
import { Button } from "@/components/ui/button";
import { limitPrompt, promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import type { ImageLayout, ImageVersion } from "@/features/images/api";
import { formatPriceVnd } from "@/features/images/sizes";
import type { CapabilityState } from "@/features/images/useCapability";
import { QuoteSummary, useQuote } from "@/features/billing/QuoteSummary";
import { ChargeReceipt } from "@/features/billing/ChargeReceipt";
import { LayoutPicker } from "./LayoutPicker";
import { readImageDraft, selectionOf, type ImageDraft } from "./layoutPrompt";
import { ImageBillingSelect, imageBillingCopy, resolveImageBilling, type ImageBillingSelection, type ImageBillingSelectProps, type ImageCredentialsState, type ImageProvider } from "@/features/image-billing";
import type { EditDraftSource, useImageEdit } from "./useImageEdit";
import styles from "./generation.module.css";

const MAX_IMAGE_BYTES = 8 * 1024 * 1024;

const PLATFORM = { source: "platform" } as const;
const failureMessages = {
  provider_outcome_unknown: "outcomeUnknown",
  image_credential_not_found: "credentialUnavailable",
  invalid_api_key: "credentialRejected",
  provider_unavailable: "providerUnavailable",
  insufficient_balance: "insufficientBalance",
  rate_limit_exceeded: "rateLimit",
} as const;

export function ImageEditForm({ edit, editPriceVnd, capability, selectedVersion, versions, assetId, platformAvailable, providers, credentials, onManageCredentials, onRetryCredentials, onViewResult, layouts, generatedAssetId, generatedDraft, onDraftDirtyChange }: {
  capability: CapabilityState;
  editPriceVnd?: number;
  layouts?: ImageLayout[];
  generatedAssetId?: string | null;
  generatedDraft?: ImageDraft;
  edit: ReturnType<typeof useImageEdit>;
  selectedVersion?: ImageVersion;
  versions: ImageVersion[];
  assetId?: string;
  platformAvailable: boolean;
  providers: readonly ImageProvider[];
  credentials: ImageCredentialsState;
  onManageCredentials?: ImageBillingSelectProps["onManageCredentials"];
  onRetryCredentials: () => void;
  onViewResult: () => void;
  onDraftDirtyChange: (dirty: boolean) => void;
}) {
  const t = useTranslations("generation.imageEdit");
  const vi = useLocale() === "vi";
  const labels = imageBillingCopy[vi ? "vi" : "en"];
  const [choice, setChoice] = useState<ImageBillingSelection>(PLATFORM);
  const [pickedSource, setPickedSource] = useState<EditDraftSource>();
  const [pickedPrompt, setPickedPrompt] = useState<ImageDraft | null>(null);
  const [recoverable, setRecoverable] = useState(false);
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
  const dirty = (pickedSource !== undefined || pickedPrompt !== null) && !(retrying && recoverable);
  useEffect(() => { onDraftDirtyChange(dirty); }, [dirty, onDraftDirtyChange]);
  useEffect(() => () => onDraftDirtyChange(false), [onDraftDirtyChange]);

  const uncertainJobId = edit.unknownJob?.jobId;
  const startsAnotherPaidEdit = Boolean(uncertainJobId && !retrying);
  const locked = Boolean(edit.busy || edit.pending || retrying);
  const billing = resolveImageBilling(choice, credentials, platformAvailable).billing;
  const billingAvailable = billing !== null && (billing.source === "platform" || providers.includes(billing.provider));
  const disabled = !platformAvailable && providers.length === 0;
  const displayed = locked && frozen ? frozen.imageBilling ?? PLATFORM : choice;
  // A job recovered by status alone does not expose the payer. Do not
  // present the next-edit default as the payer of that running job.
  const showBilling = (!locked || Boolean(frozen) || edit.busy === "uploading") &&
    (providers.length > 0 || displayed.source === "user");
  const metered = !!capability.billing && capability.providerMode === "real" && displayed.source === "platform";
  const layout = { layoutId: imageDraft.layoutId, variantId: imageDraft.variantId };
  const quote = useQuote(!locked && edit.artifactId && billingAvailable && prompt.trim() && source && !("file" in source)
    ? { operation: "edit", projectId: edit.projectId, artifactId: edit.artifactId,
      input: { ...source, ...layout, prompt: prompt.trim() } } : null, displayed.source === "user", capability);
  const canSubmit = !edit.busy && !edit.pending && !quote.blocked && (retrying ||
    (!fileError && billingAvailable && (!startsAnotherPaidEdit || confirmedNewEditForJob === uncertainJobId) &&
      source && prompt.trim() && promptLength(prompt) <= PROMPT_MAX_LENGTH));
  const failure = edit.job?.errorCode;
  const failureMessage = failure && Object.hasOwn(failureMessages, failure)
    ? failureMessages[failure as keyof typeof failureMessages] : "editFailed";
  const progress = edit.busy === "checking" ? undefined : edit.busy ??
    (edit.pending && edit.error !== "statusFailed" ? "running" : undefined);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canSubmit) return;
    const confirmation = confirmedNewEditForJob;
    if (!metered || !file) setConfirmedNewEditForJob(undefined);
    const outcome = await edit.submit(source, prompt, billingAvailable ? billing : null, confirmation, layout,
      metered ? { token: quote.token, onUpload: selected => { setFilePreview(undefined); setPickedSource(selected); } } : undefined);
    setRecoverable(outcome === "recoverable");
    if (outcome === "accepted") {
      setPickedSource(undefined);
      setPickedPrompt(null);
      setFilePreview(undefined);
    } else if (outcome === "keep-draft" && retrying && frozen) {
      // A replay restored after navigation may have no local draft of its own.
      setPickedSource(previous => previous ?? source);
      setPickedPrompt(previous => previous ?? readImageDraft(frozen));
    }
  }

  return <section className={styles.imageEdit} aria-labelledby="image-edit-heading">
    <div className={styles.historyHeader}><h3 id="image-edit-heading">{t("title")}</h3>
      {!locked && !showBilling && <span className={styles.fieldHelp}>{t(disabled ? "providerUnavailable" : "defaultProvider")}</span>}</div>
    <form onSubmit={handleSubmit}>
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
      {showBilling && <ImageBillingSelect value={displayed} onChange={setChoice}
        credentials={credentials} platformAvailable={platformAvailable} availableProviders={providers}
        providerUnavailable={t("providerUnavailable")} disabled={locked}
        onManageCredentials={onManageCredentials} onRetryCredentials={onRetryCredentials}
        labels={{ ...labels, source: t("billingSource") }} />}
      {progress && <p className={styles.fieldHelp} role="status"><LoaderCircle size={15} className="inline animate-spin motion-reduce:animate-none" /> {t(progress)}</p>}
      {edit.error && <p className={styles.error} role="alert">{t(edit.error)}</p>}
      {(startsAnotherPaidEdit || edit.error === "statusFailed" || edit.error === "lookupFailed") &&
        <Button type="button" size="sm" variant="outline" disabled={Boolean(edit.busy)} onClick={() => {
          setConfirmedNewEditForJob(undefined);
          void edit.retryStatus();
        }}>{t("checkStatus")}</Button>}
      {(edit.job?.status === "failed" || edit.job?.status === "cancelled") &&
        <p className={styles.error} role="alert">{t(failureMessage)}</p>}
      {startsAnotherPaidEdit && <label className={styles.imageEditActions}>
        <input type="checkbox" checked={confirmedNewEditForJob === uncertainJobId} disabled={disabled || locked}
          onChange={event => setConfirmedNewEditForJob(event.target.checked ? uncertainJobId : undefined)} />
        {t("confirmNewCharge")}
      </label>}
      <ChargeReceipt jobId={edit.job?.jobId} charge={edit.job?.creditCharge} />
      {source && !locked && <QuoteSummary quote={quote} />}
      {source && !locked && !metered && platformAvailable && displayed.source === "platform" && editPriceVnd !== undefined &&
        <p className={styles.fieldHelp}>{t("estimatedPrice", { price: formatPriceVnd(editPriceVnd) })}</p>}
      {(source || retrying) && <Button type="submit" size="sm" disabled={!canSubmit}>
        {retrying ? t("retryRequest") : metered && file ? (vi ? "Tải ảnh lên và xem giá" : "Upload and get quote") : startsAnotherPaidEdit ? t("submitNewEdit") : t("submit")}
        {quote.credits && " · " + quote.credits}
      </Button>}
      {edit.job?.status === "succeeded" && edit.job.resultAssetId && <div className={styles.imageEditActions}>
        <span className={styles.fieldHelp} role="status">{t("succeeded")}</span>
        <Button type="button" size="sm" variant="outline" onClick={onViewResult}>{t("viewResult")}</Button>
      </div>}
    </form>
  </section>;
}
