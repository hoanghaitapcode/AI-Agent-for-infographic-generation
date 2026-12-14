"use client";

import Link from "next/link";
import { useEffect, useId, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { ArrowUpRight, Check, Coins, FileImage, FolderOpen, ImagePlus, Info, LoaderCircle, RefreshCw, Sparkles, WandSparkles } from "lucide-react";
import { Brand } from "@/components/common/Brand";
import { Button } from "@/components/ui/button";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { useImageGeneration } from "./useImageGeneration";
import { LayoutPicker } from "./LayoutPicker";
import type { ImageDraft } from "./layoutPrompt";
import { limitPrompt, promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import { useImageVersions } from "./useImageVersions";
import { ImageVersionStrip } from "./ImageVersionStrip";
import { ImageEditForm } from "./ImageEditForm";
import { useImageEdit } from "./useImageEdit";
import { useCapability } from "@/features/images/useCapability";
import {
  ImageBillingSelect,
  ImageCredentialsPanel,
  imageBillingCopy,
  resolveImageBilling,
  type ImageBillingSelection,
  type ImageProvider,
} from "@/features/image-billing";
import { useImageCredentials } from "@/features/image-billing/useImageCredentials";
import { getPromptErrorTitle, getPromptErrorDescription } from "@/features/images/language";
import {
  ASPECT_RATIOS,
  RESOLUTION_TIERS,
  QUALITY_OPTIONS,
  getImageDimensions,
  getImagePriceVnd,
  formatPriceVnd,
  type AspectRatio,
  type ResolutionTier,
  type ImageQuality,
} from "@/features/images/sizes";
import { GeneratedResult } from "./GeneratedResult";
import styles from "./generation.module.css";
import type { NavigationState } from "@/types/navigation";
import type { Project } from "@/features/projects/types";
import type { Artifact } from "@/features/artifacts/types";
import type { DocumentSpec } from "@/features/editor/types";

const EXAMPLES = ["nature", "education", "technology"] as const;
const PLATFORM_BILLING = { source: "platform" } as const;
const NO_PERSONAL_PROVIDERS: readonly ImageProvider[] = [];

const billingTexts = {
  vi: {
    providerUnavailable: "Nhà cung cấp này hiện không hỗ trợ tạo ảnh bằng khóa cá nhân. Hãy chọn nguồn phí khác.",
    credentialError: "Khóa đã chọn không dùng được. Hãy tải lại danh sách khóa hoặc chọn khóa khác.",
    providerDefaults: "Nhà cung cấp dùng kích thước và chất lượng mặc định.",
    closeKeys: "Đóng phần quản lý khóa",
  },
  en: {
    providerUnavailable: "This provider is not available for personal keys. Choose another billing source.",
    credentialError: "The selected key is unavailable. Reload the key list or choose a different key.",
    providerDefaults: "The provider uses its default image size and quality.",
    closeKeys: "Close key management",
  },
};

type GenerationPageProps = {
  projectId: string;
  initialTargetId?: string;
  artifactId?: string;
  initialPrompt?: string;
  embedded?: boolean;
  initialProject?: Project;
  initialArtifact?: Artifact;
  initialDocument?: DocumentSpec;
  onArtifactChanged?: (id: string, change: ImageDraft & { revision: number }) => void;
  onNavigationStateChange?: (state: NavigationState) => void;
};

const knownGenerationErrorCodes = [
  "insufficient_balance", "invalid_api_key", "rate_limit_exceeded", "too_many_jobs",
  "server_draining", "content_policy_violation", "invalid_size", "invalid_quality",
  "image_truncated", "invalid_image", "too_many_images", "images_too_large",
  "prompt_too_long", "invalid_request", "provider_unavailable", "provider_timeout",
] as const;

export function GenerationPage(props: GenerationPageProps) {
  return <GenerationStudio key={`${props.projectId}:${props.artifactId ?? "legacy"}:${props.initialTargetId ?? "new"}`} {...props} />;
}

function GenerationStudio({ projectId, initialTargetId, artifactId, initialPrompt, initialProject, initialArtifact, initialDocument, embedded, onArtifactChanged, onNavigationStateChange }: GenerationPageProps) {
  const t = useTranslations("generation");
  const s = useTranslations("generation.studio");
  const tc = useTranslations("capability");
  const locale = useLocale() === "vi" ? "vi" : "en";
  const labels = imageBillingCopy[locale];
  const billingText = billingTexts[locale];
  const keyManagerId = useId();
  const billingBlock = useRef<HTMLDivElement>(null);
  const keyManager = useRef<HTMLDivElement>(null);
  const keyManagerOpener = useRef<HTMLButtonElement | null>(null);
  const generation = useImageGeneration(projectId, initialTargetId, artifactId, initialPrompt, { project: initialProject, artifact: initialArtifact, document: initialDocument });
  const capability = useCapability();
  const { job, attempt, busy, pollError, loading, loadError } = generation;
  const waiting = Boolean(attempt?.jobId && (!job || job.status === "queued" || job.status === "running"));
  const unresolved = Boolean(attempt && !attempt.jobId);
  const accountScope = generation.accountScopeKey;
  const [choice, setChoice] = useState<{ scope: string; value: ImageBillingSelection } | null>(null);
  const [manager, setManager] = useState<{ scope: string; provider: ImageProvider } | null>(null);
  const privateProviders = capability.byokProviders ?? NO_PERSONAL_PROVIDERS;
  const hasPrivateProviders = privateProviders.length > 0;
  const editProviders = capability.imageEdit?.byokProviders ?? NO_PERSONAL_PROVIDERS;
  const credentials = useImageCredentials(accountScope, hasPrivateProviders || editProviders.length > 0);
  const selected = choice && choice.scope === accountScope ? choice.value : PLATFORM_BILLING;
  const displayedBilling = waiting || unresolved ? attempt?.imageBilling ?? PLATFORM_BILLING : selected;
  const platformAvailable = !(capability.status === "ready" && capability.providerMode === "unavailable");
  const canSelectPrivate = credentials.visible && hasPrivateProviders;
  // An in-progress request or a previously selected personal source never silently disappears.
  const showBilling = canSelectPrivate || displayedBilling.source === "user";
  const billingResolution = resolveImageBilling(selected, credentials.state, platformAvailable);
  const selectedAvailable = selected.source === "platform"
    ? platformAvailable
    : canSelectPrivate && privateProviders.includes(selected.provider) && billingResolution.billing !== null;
  const useGpti2Settings = displayedBilling.source === "platform" || displayedBilling.provider === "gpti2";
  // The existing formula is InfoCraft's GPTi2 estimate, not a quote for a personal account.
  const showEstimate = displayedBilling.source === "platform" && platformAvailable;
  const canManage = credentials.visible && (hasPrivateProviders || editProviders.length > 0);
  const managerProvider = manager && manager.scope === accountScope && canManage ? manager.provider : null;
  const generationLocked = !platformAvailable && !showBilling;
  const locked = Boolean(busy || waiting || pollError || unresolved || !generation.sessionReady || generationLocked);
  const billingInlineError =
    generation.billingError === "credential" ? billingText.credentialError
      : generation.billingError === "provider"
        ? selected.source === "platform" ? labels.issues.platformUnavailable : billingText.providerUnavailable
        : undefined;

  useEffect(() => {
    if (managerProvider) keyManager.current?.focus();
  }, [managerProvider]);

  function manageKeys(provider: ImageProvider, trigger: HTMLButtonElement) {
    if (!accountScope || !canManage) return;
    keyManagerOpener.current = trigger;
    setManager({ scope: accountScope, provider });
  }

  function refreshBilling() {
    if (generation.billingError === "provider") {
      capability.retry();
    } else {
      if (generation.billingError === "credential" && accountScope && selected.source === "user") {
        setChoice({ scope: accountScope, value: { ...selected, credentialId: null } });
      }
      credentials.retry();
    }
    generation.clearBillingError();
  }

  function closeKeyManager() {
    const trigger = keyManagerOpener.current;
    keyManagerOpener.current = null;
    setManager(null);
    // Either billing form can open the shared panel. Restore its own trigger.
    if (trigger?.isConnected && !trigger.matches(":disabled")) {
      trigger.focus();
    } else {
      billingBlock.current?.focus();
    }
  }
  const isMock = job?.providerMode === "mock";
  const images = generation.document?.elements.filter(element => element.kind === "image") ?? [];
  const edit = useImageEdit(projectId, artifactId, generation.sessionScope);
  const editedJob = edit.job?.status === "succeeded" ? edit.job : undefined;
  const history = useImageVersions(projectId, artifactId, generation.sessionScope, job?.versionId, editedJob?.versionId);
  const selectedVersion = history.selected;
  const [openedEdit, setOpenedEdit] = useState<{ editJobId: string; sessionScope: number | null; generationJobId?: string } | null>(null);
  const openedEditAsset = openedEdit?.sessionScope === generation.sessionScope && openedEdit?.generationJobId === job?.jobId &&
    openedEdit?.editJobId === editedJob?.jobId ? editedJob?.resultAssetId : undefined;
  const visibleVersion = openedEditAsset ? history.items.find(version => version.versionId === editedJob?.versionId) : selectedVersion;
  const target = images.find(image => image.id === generation.targetId);
  const [aspectRatio, setAspectRatio] = useState<AspectRatio>("1:1");
  const [resolution, setResolution] = useState<ResolutionTier>("1k");
  const [quality, setQuality] = useState<ImageQuality>("low");
  const currentSize = getImageDimensions(aspectRatio, resolution);
  const savedAsset = generation.document?.elements.flatMap(element => element.kind === "image" && element.assetId ? [element.assetId] : [])[0];
  const fallbackAsset = job?.status === "succeeded" && !pollError ? job.resultAssetId : !job && !waiting && busy !== "generate" ? savedAsset : undefined;
  const editFallback = !job || job.status !== "succeeded" ? editedJob?.resultAssetId : undefined;
  const resultAsset = generation.sessionReady ? openedEditAsset ?? visibleVersion?.assetId ?? editFallback ?? fallbackAsset : undefined;
  const isEditedResult = Boolean(openedEditAsset || visibleVersion?.operation === "edit" || (!visibleVersion && editFallback));
  const hasResult = Boolean(resultAsset);
  const pending = waiting || busy === "generate";
  const canGenerate = generation.sessionReady && !busy && !waiting && !pollError &&
    (unresolved || (Boolean(generation.prompt.trim()) && promptLength(generation.prompt) <= PROMPT_MAX_LENGTH && selectedAvailable && !generation.billingError));
  const status = pollError ? "interrupted" : pending ? "creating" : hasResult ? "ready" : "empty";
  const failed = job?.status === "failed" || job?.status === "cancelled";
  const failedCode = failed && knownGenerationErrorCodes.find(code => code === job.errorCode) || undefined;
  const failureTitle = failedCode
    ? getPromptErrorTitle(failedCode, generation.prompt, t(`errorCodes.${failedCode}`))
    : t(`statuses.${job?.status ?? "failed"}`);
  const failureDetail = getPromptErrorDescription(failedCode, generation.prompt, attempt?.imageBilling?.source === "user" ? undefined : job?.error) || s("emptyHelp");
  const unknownOutcome = job?.errorCode === "provider_outcome_unknown";
  const statusTitle = pollError ? s("interruptedTitle") : pending ? t(`statuses.${job?.status ?? "queued"}`) : unknownOutcome ? t("providerOutcomeUnknownTitle") : failed ? failureTitle : s("emptyTitle");
  const statusHelp = pollError ? t(pollError) : pending ? t("waitingHelp") : unknownOutcome ? t("providerOutcomeUnknownHelp") : failed ? failureDetail : s("emptyHelp");
  const retryStatus = (pollError || unknownOutcome) && <Button type="button" size="sm" variant="outline" onClick={generation.retryPolling}><RefreshCw />{t("checkStatus")}</Button>;
  const versionConflict = visibleVersion && generation.actionError === "imageHistory.conflict";
  useEffect(() => {
    onNavigationStateChange?.({ dirty: generation.promptDirty, busy: Boolean(busy || generation.savingPrompt) });
    return () => onNavigationStateChange?.({ dirty: false, busy: false });
  }, [onNavigationStateChange, generation.promptDirty, generation.savingPrompt, busy]);
  const revision = generation.document?.revision;
  useEffect(() => {
    if (!loading && artifactId && revision && !generation.promptDirty) {
      onArtifactChanged?.(artifactId, { revision, layoutId: undefined, variantId: undefined, ...generation.imageDraft });
    }
  }, [onArtifactChanged, artifactId, revision, generation.imageDraft, generation.promptDirty, loading]);
  useEffect(() => {
    if (!generation.promptDirty) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [generation.promptDirty]);

  return <div className={`app-theme ${styles.shell} ${embedded ? styles.embedded : ""}`}>
    {!embedded && <aside className={styles.sidebar}>
      <div className={styles.brand}><Brand href="/projects" /></div>
      <p className={styles.navLabel}>{s("workspace")}</p>
      <nav aria-label={s("navigation")} className={styles.sideNav}>
        <Link href="/projects"><FolderOpen size={18} />{t("backProjects")}</Link>
        <Link href={`/projects/${projectId}/generate`} aria-current="page"><Sparkles size={18} />{s("createImage")}</Link>
      </nav>
      <div className={styles.sidebarBottom}><span className={styles.sidebarSymbol}><WandSparkles size={22} /></span><p>{s("sidebarTitle")}</p><span>{s("sidebarHelp")}</span>
      </div>
    </aside>}

    <div className={styles.workspace}>
      {!embedded && <header className={styles.header}>
        <div className={styles.mobileBrand}><Brand href="/projects" /></div>
        <div className={styles.breadcrumb}><Link href="/projects">{t("backProjects")}</Link><span>/</span><span>{generation.project?.name ?? s("untitled")}</span></div>
        <div className={styles.headerActions}><LanguageSwitcher /><ThemeSwitcher /></div>
      </header>}

      {loading ? <main className={styles.loading} role="status"><LoaderCircle className="animate-spin motion-reduce:animate-none" />{t("loading")}</main>
        : loadError ? <main className={styles.loading}><p role="alert" className="text-destructive">{t(loadError)}</p><Button onClick={generation.refresh}>{t("retry")}</Button><Link href="/projects">{t("backProjects")}</Link></main>
          : <main id="generation-main" className={styles.main}>
            <div className={styles.pageHeading}><span className={styles.eyebrow}><Sparkles size={13} />{s("eyebrow")}</span><h1>{s("title")}</h1><p>{s("description")}</p></div>
            <div className={styles.body}>
              <section className={styles.promptPanel} aria-labelledby="prompt-heading">
                <div className={styles.panelHeading}><span className={styles.panelIcon}><WandSparkles size={17} /></span><div><h2 id="prompt-heading">{s("promptHeading")}</h2><p>{s("promptDescription")}</p></div></div>
                <form onSubmit={event => {
                  event.preventDefault();
                  if (!canGenerate) return;
                  if (unresolved) {
                    // A reloaded attempt can be the only record of the selected source.
                    // Retain it when a definitive retry failure clears the attempt.
                    if (attempt?.imageBilling && accountScope) setChoice({ scope: accountScope, value: attempt.imageBilling });
                    void generation.generate();
                    return;
                  }
                  void generation.generate({
                    ...(useGpti2Settings ? { size: currentSize, quality } : {}),
                    ...(billingResolution.billing?.source === "user" ? { imageBilling: billingResolution.billing } : {}),
                  });
                }}>
                  <label htmlFor="generation-prompt" className={styles.inputLabel}>{t("promptLabel")}</label>
                  <div className={styles.promptBox}>
                    <textarea id="generation-prompt" rows={9} value={generation.prompt} disabled={locked} placeholder={t("promptPlaceholder")} aria-describedby="prompt-help prompt-count"
                      onChange={event => generation.setPrompt(limitPrompt(event.target.value))} />
                    <div className={styles.promptTools}><Button type="button" variant="ghost" size="sm" disabled={locked || !generation.prompt.trim()} onClick={() => void generation.enhance()}>{busy === "enhance" ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <WandSparkles />}{t("enhance")}</Button><span id="prompt-count">{promptLength(generation.prompt).toLocaleString("en-US")} / {PROMPT_MAX_LENGTH.toLocaleString("en-US")}</span></div>
                  </div>
                  {generation.originalPrompt !== null && <Button type="button" variant="ghost" size="sm" className="mt-2" disabled={locked} onClick={generation.undoEnhance}>{t("undoEnhance")}</Button>}
                  <p id="prompt-help" className={styles.fieldHelp}>{s("promptHelp")}</p>
                  <LayoutPicker projectId={projectId} layouts={capability.layouts} draft={generation.imageDraft} disabled={locked} onChange={generation.setImageDraft} />

                  <div className={styles.inspiration}><p>{s("inspiration")}</p><div>{EXAMPLES.map(example => <button key={example} type="button" disabled={locked} onClick={() => generation.setPrompt(s(`examplePrompts.${example}`))}><span>{s(`examples.${example}`)}</span><ArrowUpRight size={13} /></button>)}</div></div>

                  <div className={styles.destination}><label htmlFor="generation-target"><FileImage size={15} />{t("target")}</label>
                    <select id="generation-target" value={generation.targetId} disabled={locked} aria-describedby="destination-help" onChange={event => generation.setTargetId(event.target.value)}>
                      <option value="">{t("newFrame")}</option>
                      {generation.targetId && !images.some(image => image.id === generation.targetId) && <option value={generation.targetId} disabled>{t("targetUnavailable")}</option>}
                      {images.map(image => <option key={image.id} value={image.id} disabled={image.locks.content}>{image.altText || image.id}{image.locks.content ? ` · ${t("locked")}` : ""}</option>)}
                    </select>
                    <p id="destination-help" className={styles.fieldHelp}>{s("destinationHelp")}</p>
                  </div>

                  {showBilling && <div ref={billingBlock} tabIndex={-1} className={styles.optionsSection}>
                    <ImageBillingSelect
                      value={displayedBilling}
                      onChange={value => {
                        if (!accountScope) return;
                        generation.clearBillingError();
                        setChoice({ scope: accountScope, value });
                      }}
                      credentials={credentials.state}
                      platformAvailable={platformAvailable}
                      availableProviders={privateProviders}
                      providerUnavailable={billingText.providerUnavailable}
                      retryLabel={generation.billingError === "provider" ? t("retry") : undefined}
                      disabled={Boolean(busy || waiting || pollError || unresolved || !accountScope)}
                      onManageCredentials={canSelectPrivate ? manageKeys : undefined}
                      onRetryCredentials={canSelectPrivate || generation.billingError === "provider" ? refreshBilling : undefined}
                      error={billingInlineError}
                      labels={labels}
                    />
                    {displayedBilling.source === "platform" && canSelectPrivate && <div>
                      <Button type="button" variant="ghost" size="sm" aria-controls={keyManagerId}
                        aria-expanded={Boolean(managerProvider)}
                        onClick={event => manageKeys(privateProviders[0]!, event.currentTarget)}>{labels.manageCredentials}</Button>
                    </div>}
                  </div>}
                  {!showBilling && hasPrivateProviders && credentials.probe !== "unsupported" && <>
                    {credentials.probe === "loading" && <p className={styles.fieldHelp} role="status">{labels.issues.credentialsLoading}</p>}
                    {credentials.probe === "error" && <div className={styles.notice}>
                      <p role="alert">{labels.issues.credentialsUnavailable}</p>
                      <Button type="button" variant="ghost" size="sm" onClick={credentials.retry}>{labels.retry}</Button>
                    </div>}
                  </>}
                  {!showBilling && billingInlineError && <div className={styles.notice}>
                    <p className={styles.error} role="alert">{billingInlineError}</p>
                    <Button type="button" variant="ghost" size="sm" onClick={refreshBilling}>{t("retry")}</Button>
                  </div>}

                  {useGpti2Settings ? <div className={styles.optionsSection}>
                    <div className={styles.optionGroup}>
                      <div className={styles.optionGroupHeader}>
                        <label className={styles.optionLabel} htmlFor="generation-aspect-ratio">
                          {t("aspectRatio")}
                        </label>
                        <span className={styles.optionValueBadge}>{aspectRatio}</span>
                      </div>
                      <select
                        id="generation-aspect-ratio"
                        className={styles.optionSelect}
                        value={aspectRatio}
                        disabled={locked}
                        onChange={e => setAspectRatio(e.target.value as AspectRatio)}
                      >
                        {ASPECT_RATIOS.map(r => (
                          <option key={r.id} value={r.id}>
                            {r.label} — {r.descriptionVi}
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className={styles.optionGroup}>
                      <div className={styles.optionGroupHeader}>
                        <span className={styles.optionLabel}>{t("resolution")}</span>
                        <span className={styles.optionValueBadge}>{currentSize}</span>
                      </div>
                      <div className={styles.optionPills}>
                        {RESOLUTION_TIERS.map(res => {
                          const dim = getImageDimensions(aspectRatio, res.id);
                          return (
                            <button
                              key={res.id}
                              type="button"
                              className={styles.optionPill}
                              data-selected={resolution === res.id}
                              disabled={locked}
                              onClick={() => setResolution(res.id)}
                            >
                              <span>{res.label}</span> ({dim})
                            </button>
                          );
                        })}
                      </div>
                    </div>

                    <div className={styles.optionGroup}>
                      <div className={styles.optionGroupHeader}>
                        <span className={styles.optionLabel}>{t("quality")}</span>
                        <span className={styles.optionValueBadge}>{quality.toUpperCase()}</span>
                      </div>
                      <div className={styles.optionPills}>
                        {QUALITY_OPTIONS.map(q => {
                          const price = getImagePriceVnd(currentSize, q.id);
                          return (
                            <button
                              key={q.id}
                              type="button"
                              className={styles.optionPill}
                              data-selected={quality === q.id}
                              disabled={locked}
                              onClick={() => setQuality(q.id)}
                              title={showEstimate ? q.detailVi : undefined}
                            >
                              <span>{q.labelVi.replace(/\s*\(\d+đ\)/, "")}</span>
                              {showEstimate && <span className={styles.pillPrice}>({formatPriceVnd(price)})</span>}
                            </button>
                          );
                        })}
                      </div>
                    </div>

                    {showEstimate && <div className={styles.priceEstimateRow}>
                      <div className={styles.priceEstimateLabel}>
                        <Coins size={15} />
                        <span>{t("estimatedPrice")}</span>
                      </div>
                      <span className={styles.priceEstimateValue}>
                        {formatPriceVnd(getImagePriceVnd(currentSize, quality))}
                      </span>
                    </div>}
                  </div> : <p className={styles.fieldHelp}>{billingText.providerDefaults}</p>}

                  {generation.actionError && <p role="alert" className={styles.error}>{t(generation.actionError)}</p>}
                  {generation.draftError && <div className={styles.error} role="alert"><p>{t("draftSaveFailed")}</p><Button type="button" size="sm" variant="outline" onClick={generation.retrySavePrompt}>{t("retry")}</Button></div>}
                  {unresolved && <p role="status" className={styles.notice}>{t("unconfirmed")}</p>}
                  {(generation.actionError === "sessionExpired" || pollError === "sessionExpired") && <Button asChild variant="outline" className="mt-4"><Link href={`/login?next=${encodeURIComponent(`/projects/${projectId}/generate`)}`}>{t("login")}</Link></Button>}
                  <div className={styles.submitArea}>
                    <Button
                      type="submit"
                      disabled={!canGenerate}
                      className={styles.generateButton}
                      aria-label={busy === "generate" ? t("submitting") : waiting ? s("creating") : unresolved ? t("retryRequest") : job ? t("generateAgain") : t("generate")}
                    >
                      {busy === "generate" || waiting ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <Sparkles />}
                      <span>{busy === "generate" ? t("submitting") : waiting ? s("creating") : unresolved ? t("retryRequest") : job ? t("generateAgain") : t("generate")}</span>
                      {showEstimate && <span className={styles.buttonPriceBadge} aria-hidden="true">· {formatPriceVnd(getImagePriceVnd(currentSize, quality))}</span>}
                    </Button>
                    <span><Check size={12} />{s("oneImage")}</span>
                  </div>
                </form>
                {accountScope && managerProvider && <div id={keyManagerId} ref={keyManager} tabIndex={-1} className={styles.optionsSection}>
                  <div>
                    <Button type="button" variant="ghost" size="sm" onClick={closeKeyManager}>{billingText.closeKeys}</Button>
                  </div>
                  <ImageCredentialsPanel
                    key={managerProvider}
                    accountScopeKey={accountScope}
                    state={credentials.state}
                    initialProvider={managerProvider}
                    onAdd={credentials.add}
                    onRevoke={credentials.revoke}
                    onRetry={credentials.retry}
                    labels={labels}
                  />
                </div>}
              </section>

              <section className={styles.resultPanel} aria-labelledby="result-heading" aria-busy={pending && !pollError}>
                <div className={styles.resultHeading}><h2 id="result-heading">{s("result")}</h2><span className={styles.statusBadge} data-status={status}><i />{s(`status.${status}`)}</span></div>
                {resultAsset ? <GeneratedResult
                  key={visibleVersion?.versionId ?? resultAsset}
                  assetId={resultAsset}
                  applied={visibleVersion ? target?.assetId === visibleVersion.assetId : generation.applied || !job}
                  canApply={visibleVersion ? Boolean(target && !target.locks.content) : Boolean(!isEditedResult && job && generation.targetId === job.targetId)}
                  showApply={!isEditedResult || Boolean(visibleVersion && target && !target.locks.content)}
                  busy={busy !== null || pending}
                  applyError={generation.actionError ? t(generation.actionError) : undefined}
                  onApply={() => generation.apply(visibleVersion)}
                  onReloadDocument={versionConflict ? generation.reloadDocument : undefined}
                />
                  : <div className={styles.previewStage}>
                    <div className={styles.previewArt} aria-hidden="true"><span className={styles.artBack} /><span className={styles.artFront}>{pending && !pollError ? <LoaderCircle className="animate-spin motion-reduce:animate-none" size={32} /> : <ImagePlus size={36} strokeWidth={1.3} />}</span><i /><i /><i /></div>
                    <h3 role="status">{statusTitle}</h3>
                    <p>{statusHelp}</p>
                    {retryStatus}
                    {!pending && !pollError && !unknownOutcome && <span className={styles.previewLabel}>{s("previewLabel")}</span>}
                  </div>}
                {artifactId && generation.sessionReady && <>
                  <ImageVersionStrip history={history} pending={pending || edit.pending || edit.busy === "uploading" || edit.busy === "submitting"} onSelect={() => setOpenedEdit(null)} />
                  <ImageEditForm key={generation.sessionScope} edit={edit} selectedVersion={visibleVersion} versions={history.items} assetId={resultAsset}
                    layouts={capability.layouts} generatedAssetId={job?.resultAssetId} generatedDraft={attempt ?? undefined}
                    platformAvailable={capability.status === "ready" && (capability.imageEdit?.available ?? platformAvailable)}
                    providers={editProviders} credentials={credentials.state}
                    onManageCredentials={canManage ? manageKeys : undefined} onRetryCredentials={credentials.retry}
                    onViewResult={() => {
                      if (!editedJob?.resultAssetId) return;
                      if (editedJob.versionId) history.select(editedJob.versionId, true);
                      if (editedJob.versionId && history.items.some(version => version.versionId === editedJob.versionId)) {
                        setOpenedEdit(null);
                      } else setOpenedEdit({ editJobId: editedJob.jobId, sessionScope: generation.sessionScope, generationJobId: job?.jobId });
                    }} />
                </>}
                {hasResult && (failed || pollError) && <div className={styles.notice} role="status"><strong>{statusTitle}</strong><p>{statusHelp}</p>{retryStatus}</div>}
                <div className={styles.resultNote}><Info size={16} /><p>{t(isEditedResult ? "imageEdit.resultHelp" : "resultHelp")}</p></div>
                {capability.status === "loading" && <p className={styles.notice}>{tc("loading")}</p>}
                {capability.status === "error" && <div className={styles.notice}>
                  <p role="alert">{tc("loadFailed")}</p>
                  <Button type="button" variant="ghost" size="sm" onClick={capability.retry}>{tc("retryStudio")}</Button>
                </div>}
                {capability.status === "ready" && <p className={styles.notice}>{tc("current", { mode: tc(`mode.${capability.providerMode ?? "unknown"}`) })}</p>}
                {generationLocked && !unresolved && <p role="status" className={styles.notice}>{tc("unavailableLock")}</p>}
                {isMock && <p className={styles.notice}>{t("mockNotice")}</p>}
                <div className={styles.previewCaption}><Sparkles size={12} />{s("poweredBy")}</div>
              </section>
            </div>
          </main>}
    </div>
  </div>;
}
