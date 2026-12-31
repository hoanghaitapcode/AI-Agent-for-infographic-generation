"use client";

import Link from "next/link";
import { flushSync } from "react-dom";
import { useEffect, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { ArrowDown, ArrowUpRight, Coins, FileImage, FolderOpen, Image as ImageIcon, LoaderCircle, RefreshCw, Sparkles, WandSparkles } from "lucide-react";
import { Brand } from "@/components/common/Brand";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/common/Modal";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { WalletButton } from "@/features/billing/WalletButton";
import { designPreparationErrors, useImageGeneration } from "./useImageGeneration";
import { useDesignSuggestions } from "./useDesignSuggestions";
import { useContentReview } from "./useContentReview";
import { DesignPlanner } from "./DesignPlanner";
import { ContentPreview, ModelPrompt, ReviewEditor, ReviewMode, SourceInput } from "./ContentReview";
import { LayoutPicker } from "./LayoutPicker";
import { StylePicker } from "./StylePicker";
import { selectionOf, type ImageDraft } from "./layoutPrompt";
import { useQuote, QuoteSummary } from "@/features/billing/QuoteSummary";
import { ChargeReceipt } from "@/features/billing/ChargeReceipt";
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
import { useImagePricing } from "@/features/images/useImagePricing";
import {
  ASPECT_RATIOS,
  RESOLUTION_TIERS,
  QUALITY_OPTIONS,
  getImageDimensions,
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
import { PosterStudio } from "./poster/PosterStudio";
import { isPoster, recoverPlan } from "./poster/model";
import posterStyles from "./poster/poster.module.css";
import { SavedDocumentExport } from "./SavedDocumentExport";

const EXAMPLES = ["nature", "education", "technology"] as const;
const PLATFORM_BILLING = { source: "platform" } as const;
const NO_PERSONAL_PROVIDERS: readonly ImageProvider[] = [];

const billingTexts = {
  vi: {
    providerUnavailable: "Nhà cung cấp này hiện không hỗ trợ tạo ảnh bằng khóa cá nhân. Hãy chọn nguồn phí khác.",
    credentialError: "Khóa đã chọn không dùng được. Hãy tải lại danh sách khóa hoặc chọn khóa khác.",
    providerDefaults: "Nhà cung cấp dùng kích thước và chất lượng mặc định.",
    keyManagerHelp: "Lưu và thu hồi khóa cá nhân dùng để tạo ảnh.",
    closeKeys: "Đóng phần quản lý khóa",
  },
  en: {
    providerUnavailable: "This provider is not available for personal keys. Choose another billing source.",
    credentialError: "The selected key is unavailable. Reload the key list or choose a different key.",
    providerDefaults: "The provider uses its default image size and quality.",
    keyManagerHelp: "Add or revoke personal keys used for image generation.",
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
  const keyManagerOpener = useRef<HTMLElement | null>(null);
  const billingBlock = useRef<HTMLDivElement>(null);
  const promptPanel = useRef<HTMLElement>(null);
  const generation = useImageGeneration(projectId, initialTargetId, artifactId, initialPrompt, { project: initialProject, artifact: initialArtifact, document: initialDocument });
  const capability = useCapability();
  const { job, attempt, busy, pollError, loading, loadError } = generation;
  const resultHeading = useRef<HTMLHeadingElement>(null);
  const designFields = useRef<HTMLFieldSetElement>(null);
  const savedDocument = generation.sessionReady &&
    generation.document?.elements.some(element => element.kind !== "image" || element.assetId)
    ? generation.document : undefined;
  const waiting = Boolean(attempt?.jobId && (!job || job.status === "queued" || job.status === "running"));
  const unresolved = Boolean(attempt && !attempt.jobId);
  const accountScope = generation.accountScopeKey;
  const suggestions = useDesignSuggestions({
    projectId, accountScope, locale, prompt: generation.prompt, layouts: capability.layouts, styles: capability.styles,
  });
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
  // Generation and editing select a payer independently.
  const platformPricing = useImagePricing(capability.providerMode === "real" ? generation.sessionScope : null);
  const generationPricing = displayedBilling.source === "platform" ? platformPricing : null;
  const canManage = credentials.visible && (hasPrivateProviders || editProviders.length > 0);
  const managerProvider = manager && manager.scope === accountScope && canManage ? manager.provider : null;
  const generationLocked = !platformAvailable && !showBilling;
  const locked = Boolean(busy || waiting || pollError || unresolved || !generation.sessionReady || generationLocked);
  const billingInlineError =
    generation.billingError === "credential" ? billingText.credentialError
      : generation.billingError === "provider"
        ? selected.source === "platform" ? labels.issues.platformUnavailable : billingText.providerUnavailable
        : undefined;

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
    if (!trigger?.isConnected || trigger.matches(":disabled")) {
      keyManagerOpener.current = billingBlock.current ?? promptPanel.current;
    }
    // Restore focus after the dialog has released its focus trap.
    flushSync(() => setManager(null));
    keyManagerOpener.current?.focus();
  }

  const isMock = job?.providerMode === "mock";
  const images = generation.document?.elements.filter(element => element.kind === "image") ?? [];
  const edit = useImageEdit(projectId, artifactId, generation.sessionScope);
  const [editDraftDirty, setEditDraftDirty] = useState(false);
  const [posterState, setPosterState] = useState<NavigationState>({ dirty: false, busy: false });
  const [posterChoice, setPosterChoice] = useState<boolean>();
  const [discardPoster, setDiscardPoster] = useState(false);
  const posterAttempt = Boolean(recoverPlan(attempt?.prompt));
  const resumePoster = posterAttempt || (isPoster(generation.document) &&
    (!attempt || attempt.baseRevision < (generation.document?.revision ?? 0)) && !unresolved && !pollError);
  const poster = Boolean(artifactId && generation.sessionOwnerId && generation.document && (posterChoice ?? resumePoster));
  const [aspectRatio, setAspectRatio] = useState<AspectRatio>("1:1");
  const review = useContentReview(projectId, artifactId, generation.sessionScope, locale, generation.prompt,
    generation.setPrompt, useGpti2Settings ? aspectRatio : undefined, setAspectRatio);
  const guided = Boolean(artifactId && !poster && review.step !== "quick");
  const showDesign = !guided || review.step !== "describe";
  const showPreview = guided && review.step === "review";
  useEffect(() => {
    if (review.step !== "review") return;
    const panel = promptPanel.current;
    if (panel && panel.getBoundingClientRect().top < 0) {
      panel.scrollIntoView?.({ block: "start" });
      panel.focus({ preventScroll: true });
    }
  }, [review.step]);
  const navigationDirty = review.dirty || generation.promptDirty || editDraftDirty || posterState.dirty;
  const navigationBusy = Boolean(review.busy || posterState.busy || busy || generation.savingPrompt || edit.busy === "uploading" || edit.busy === "submitting");
  const editedJob = edit.job?.status === "succeeded" ? edit.job : undefined;
  const history = useImageVersions(projectId, artifactId, generation.sessionScope, job?.versionId, editedJob?.versionId);
  const selectedVersion = history.selected;
  const [openedEdit, setOpenedEdit] = useState<{ editJobId: string; sessionScope: number | null; generationJobId?: string } | null>(null);
  const openedEditAsset = openedEdit?.sessionScope === generation.sessionScope && openedEdit?.generationJobId === job?.jobId &&
    openedEdit?.editJobId === editedJob?.jobId ? editedJob?.resultAssetId : undefined;
  const visibleVersion = openedEditAsset ? history.items.find(version => version.versionId === editedJob?.versionId) : selectedVersion;
  const target = images.find(image => image.id === generation.targetId);
  const [resolution, setResolution] = useState<ResolutionTier>("1k");
  const [quality, setQuality] = useState<ImageQuality>("low");
  const currentSize = getImageDimensions(aspectRatio, resolution);
  const estimate = capability.billing ? undefined : generationPricing?.generate(currentSize, quality);
  const savedAsset = generation.document?.elements.flatMap(element => element.kind === "image" && element.assetId ? [element.assetId] : [])[0];
  const fallbackAsset = job?.status === "succeeded" && !pollError ? job.resultAssetId : !job && !waiting && busy !== "generate" ? savedAsset : undefined;
  const editFallback = !job || job.status !== "succeeded" ? editedJob?.resultAssetId : undefined;
  const resultAsset = generation.sessionReady ? openedEditAsset ?? visibleVersion?.assetId ?? editFallback ?? fallbackAsset : undefined;
  const isEditedResult = Boolean(openedEditAsset || visibleVersion?.operation === "edit" || (!visibleVersion && editFallback));
  const hasResult = Boolean(resultAsset);
  const pending = waiting || busy === "generate";
  const styleAvailable = !generation.imageDraft.styleId ||
    capability.styles?.some(item => item.id === generation.imageDraft.styleId);
  const reviewing = guided && review.step === "review";
  const submitPrompt = guided ? (review.saved?.input?.prompt || review.draft?.title || "") : generation.prompt;
  const reviewReady = !guided || (!review.busy && !review.dirty && !!review.draft?.title.trim() && !!review.saved?.version);
  const onDemand = displayedBilling.source === "platform" && capability.providerMode === "real" && !!capability.billing;
  const prepare = onDemand && !unresolved && (!target || (guided && !review.saved?.approved));
  const settings = {
    locale: locale as "vi" | "en",
    ...(guided ? { contentMode: "guided" as const, contentVersion: review.saved?.version } :
      { contentMode: artifactId ? "quick" as const : undefined, analysisId: suggestions.review?.analysisId }),
    ...(useGpti2Settings ? { size: currentSize, quality } : {}),
  };
  const quote = useQuote(!poster && showDesign && !locked && !prepare && reviewReady && target && generation.document &&
    submitPrompt.trim() && styleAvailable && !suggestions.pending ? {
      operation: "generate", projectId, artifactId, input: {
        prompt: submitPrompt.trim(), ...selectionOf(generation.imageDraft), ...settings,
        targetId: target.id, baseRevision: generation.document.revision,
      },
    } : null, displayedBilling.source === "user", capability);
  const canGenerate = (unresolved || (capability.status === "ready" && reviewReady && !quote.blocked && (!onDemand || prepare || !!quote.token))) && !suggestions.pending && (styleAvailable || unresolved) && generation.sessionReady && !busy && !waiting && !pollError &&
    (unresolved || (Boolean(submitPrompt.trim()) && promptLength(submitPrompt) <= PROMPT_MAX_LENGTH && selectedAvailable && !generation.billingError));
  const submitLabel = busy === "generate" ? t("submitting") : waiting ? s("creating") : unresolved ? t("retryRequest")
    : prepare ? (guided && !review.saved?.approved ? (review.vi ? "Duyệt và xem giá" : "Approve and get quote") : (review.vi ? "Chuẩn bị khung và xem giá" : "Prepare frame and get quote"))
    : reviewing && !onDemand ? (review.vi ? "Duyệt và tạo ảnh" : "Approve and generate") : job ? t("generateAgain") : t("generate");
  const status = pollError ? "interrupted" : pending ? "creating" : hasResult ? "ready" : "empty";
  const failed = job?.status === "failed" || job?.status === "cancelled";
  const failedCode = failed && knownGenerationErrorCodes.find(code => code === job.errorCode) || undefined;
  const preparation = failed && designPreparationErrors.find(code => code === job.errorCode);
  const failureTitle = preparation
    ? t(`designPreparation.${preparation}.title`)
    : failedCode
      ? getPromptErrorTitle(failedCode, generation.prompt, t(`errorCodes.${failedCode}`))
      : t(`statuses.${job?.status ?? "failed"}`);
  const failureDetail = preparation
    ? t(`designPreparation.${preparation}.help`)
    : getPromptErrorDescription(failedCode, generation.prompt, attempt?.imageBilling?.source === "user" ? undefined : job?.error) || s("emptyHelp");
  const unknownOutcome = job?.errorCode === "provider_outcome_unknown";
  const personalResultFailure = failed && attempt?.imageBilling?.source === "user" && [
    "invalid_image_data", "invalid_image", "provider_no_image", "provider_response_too_large",
    "staging_failed", "invalid_staging_receipt", "staged_data_lost", "result_persistence_failed",
  ].includes(job?.errorCode ?? "");
  const statusTitle = pollError ? s("interruptedTitle") : pending ? t(`statuses.${job?.status ?? "queued"}`) : unknownOutcome ? t("providerOutcomeUnknownTitle") : personalResultFailure ? t("personalResultUnavailableTitle") : failed ? failureTitle : s("emptyTitle");
  const emptyHelp = guided && review.step === "describe"
    ? (review.vi ? "Tạo hoặc nhập bản nháp, sau đó duyệt nội dung và chọn thiết kế trước khi tạo ảnh." : "Create or import a draft, then review the content and choose a design before generating.")
    : s("emptyHelp");
  const statusHelp = pollError ? t(pollError) : pending ? t("waitingHelp") : unknownOutcome ? t("providerOutcomeUnknownHelp") : personalResultFailure ? t("personalResultUnavailableHelp") : failed ? failureDetail : emptyHelp;
  const retryStatus = (pollError || unknownOutcome) && <Button type="button" size="sm" variant="outline" onClick={generation.retryPolling}><RefreshCw />{t("checkStatus")}</Button>;
  const versionConflict = visibleVersion && generation.actionError === "imageHistory.conflict";
  const Content = embedded ? "div" : "main";
  const StudioTitle = embedded ? "h2" : "h1";

  function focusResult() {
    resultHeading.current?.focus({ preventScroll: true });
    resultHeading.current?.scrollIntoView?.({ block: "start" });
  }

  useEffect(() => {
    onNavigationStateChange?.({ dirty: navigationDirty, busy: navigationBusy });
    return () => onNavigationStateChange?.({ dirty: false, busy: false });
  }, [onNavigationStateChange, navigationDirty, navigationBusy]);
  const revision = generation.document?.revision;
  useEffect(() => {
    if (!loading && artifactId && revision && !generation.promptDirty) {
      onArtifactChanged?.(artifactId, { revision, styleId: undefined, layoutId: undefined, variantId: undefined, ...generation.imageDraft });
    }
  }, [onArtifactChanged, artifactId, revision, generation.imageDraft, generation.promptDirty, loading]);
  useEffect(() => {
    if (!navigationDirty) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [navigationDirty]);

  function retryGeneration() {
    // Keep the selected payment source when a definitive retry clears the frozen request.
    if (attempt?.imageBilling && accountScope) setChoice({ scope: accountScope, value: attempt.imageBilling });
    void generation.generate();
  }

  const billingControls = <>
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
        <Button type="button" variant="outline" size="sm" aria-haspopup="dialog"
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

  </>;

  return <div className={`app-theme ${styles.shell} ${embedded ? styles.embedded : ""}`}>
    {!embedded && <aside className={styles.sidebar}>
      <div className={styles.brand}><Brand href="/projects" /></div>
      <p className={styles.navLabel}>{s("workspace")}</p>
      <nav aria-label={s("navigation")} className={styles.sideNav}>
        <Link href="/projects"><FolderOpen size={18} />{t("backProjects")}</Link>
        <Link href={`/projects/${projectId}/generate`} aria-current="page"><Sparkles size={18} />{s("createImage")}</Link>
      </nav>
    </aside>}

    <div className={styles.workspace}>
      {!embedded && <header className={styles.header}>
        <div className={styles.mobileBrand}><Brand href="/projects" /></div>
        <div className={styles.breadcrumb}><Link href="/projects">{t("backProjects")}</Link><span>/</span><span>{generation.project?.name ?? s("untitled")}</span></div>
        <div className={styles.headerActions}><WalletButton /><LanguageSwitcher /><ThemeSwitcher /></div>
      </header>}

      {loading ? <Content className={styles.loading} role="status"><LoaderCircle className="animate-spin motion-reduce:animate-none" />{t("loading")}</Content>
        : loadError ? <Content className={styles.loading}><p role="alert" className="text-destructive">{t(loadError)}</p><Button onClick={generation.refresh}>{t("retry")}</Button><Link href="/projects">{t("backProjects")}</Link></Content>
          : <Content id="generation-main" className={styles.main}>
            <div className={styles.pageHeading}><StudioTitle>{poster ? locale === "vi" ? "Poster có chữ chỉnh sửa được" : "Editable poster" : s("title")}</StudioTitle>
              <p>{poster ? locale === "vi" ? "Dùng chung một nền và các lớp chữ để so sánh Canvas với HTML/CSS." : "Compare Canvas and HTML/CSS with the same background and text layers." : s("description")}</p>
              {artifactId && generation.sessionReady && <div className={posterStyles.switcher + " mt-4"} role="group" aria-label={locale === "vi" ? "Chế độ tạo" : "Creation mode"}>
                <button type="button" aria-pressed={!poster} disabled={navigationBusy || pending || unresolved || Boolean(pollError)}
                  onClick={() => posterState.dirty ? setDiscardPoster(true) : setPosterChoice(false)}>{locale === "vi" ? "Sinh nguyên tấm" : "Full image"}</button>
                <button type="button" aria-pressed={poster} disabled={navigationBusy || pending || unresolved || Boolean(pollError)}
                  onClick={() => setPosterChoice(true)}>{locale === "vi" ? "Sinh nền và chèn chữ" : "Background with editable text"}</button>
              </div>}
            </div>
            <Modal open={discardPoster} onOpenChange={setDiscardPoster} title={locale === "vi" ? "Bỏ thay đổi chưa lưu?" : "Discard unsaved edits?"}
              description={locale === "vi" ? "Khi đổi chế độ, các chỉnh sửa chưa lưu trên poster sẽ mất." : "Switching modes removes unsaved poster edits."}>
              <div className="mt-4 flex justify-end gap-2">
                <Button variant="outline" onClick={() => setDiscardPoster(false)}>{t("cancel")}</Button>
                <Button onClick={() => { setDiscardPoster(false); setPosterChoice(false); }}>{locale === "vi" ? "Đổi chế độ" : "Switch modes"}</Button>
              </div>
            </Modal>
            <Modal open={Boolean(managerProvider && accountScope)} title={labels.manageCredentials} description={billingText.keyManagerHelp}
              returnFocusRef={keyManagerOpener} onOpenChange={open => { if (!open) closeKeyManager(); }} footer={<div className="flex justify-end">
                <Button type="button" variant="outline" onClick={closeKeyManager}>{billingText.closeKeys}</Button>
              </div>}>
              {accountScope && managerProvider && <div className="py-3">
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
            </Modal>
            {poster && generation.document && <div hidden={!generation.sessionReady}>
              <PosterStudio layouts={capability.layouts} styles={capability.styles} key={generation.sessionOwnerId}
                projectId={projectId} base={generation.document} generation={generation}
                history={history} pending={pending} onState={setPosterState}
                canGenerate={Boolean(generation.sessionReady && !busy && !waiting && !pollError && (unresolved || (capability.status === "ready" && selectedAvailable && !generation.billingError)))}
                capability={capability} personal={displayedBilling.source === "user"} quality={quality}
                onGenerate={(background, payment) => {
                  if (unresolved) { retryGeneration(); return; }
                  void generation.generate({
                    background, ...payment,
                    ...(useGpti2Settings ? { size: "768x1024", quality } : {}),
                    ...(billingResolution.billing?.source === "user" ? { imageBilling: billingResolution.billing } : {}),
                  });
                }}
                billing={<>{billingControls}
                  {useGpti2Settings ? <div className={styles.optionsSection}>
                    <label className={styles.optionLabel}>{t("quality")} · 768 × 1024
                      <select className={styles.optionSelect} value={quality} disabled={locked} onChange={e => setQuality(e.target.value as ImageQuality)}>
                        {QUALITY_OPTIONS.map(q => {
                          const price = generationPricing?.generate("768x1024", q.id);
                          return <option key={q.id} value={q.id}>
                            {locale === "vi" ? q.labelVi : q.labelEn}
                            {price !== undefined && " · " + formatPriceVnd(price)}
                          </option>;
                        })}
                      </select>
                    </label>
                    {generationPricing?.generate("768x1024", quality) !== undefined &&
                      <p className={styles.fieldHelp}>{t("priceNote")}</p>}
                  </div> : <p className={styles.fieldHelp}>{billingText.providerDefaults}</p>}
                  {generationLocked && <p className={styles.notice}>{tc("unavailableLock")}</p>}
                </>}
                status={<>
                  {(failed || pollError || pending || unknownOutcome) && <div role="status" className={styles.notice}><strong>{statusTitle}</strong><p>{statusHelp}</p>{retryStatus}</div>}
                  {unresolved && <p role="status" className={styles.notice}>{t("unconfirmed")}</p>}
                  {isMock && <p className={styles.notice}>{t("mockNotice")}</p>}
                </>} />
            </div>}
            <div className={styles.body} data-review={guided && review.step === "review"} hidden={poster}>
              <section ref={promptPanel} tabIndex={-1} className={styles.promptPanel} aria-labelledby="prompt-heading">
                <h2 id="prompt-heading" className={styles.panelHeading}>{!guided ? s("promptHeading") : review.step === "describe" ? (review.vi ? "1 · Mô tả" : "1 · Brief") :
                  review.step === "review" ? (review.vi ? "2 · Nội dung & thiết kế" : "2 · Content & design") :
                  (review.vi ? "3 · Kết quả" : "3 · Result")}</h2>
                {artifactId && !poster && review.step !== "review" && <ReviewMode review={review} locked={locked} />}
                <form onKeyDown={event => {
                  if (reviewing && event.key === "Enter" && event.target instanceof HTMLInputElement) event.preventDefault();
                }} onSubmit={async event => {
                  event.preventDefault();
                  if (!canGenerate || !showDesign) return;
                  if (unresolved) {
                    retryGeneration();
                    return;
                  }
                  const approved = reviewing && !(onDemand && review.saved?.approved) ? await review.run("approve") : review.saved;
                  if (guided && !approved?.approved) return;
                  if (prepare && target) return;
                  if (guided && !prepare) review.setStep("result");
                  void generation.generate({
                    ...settings, prepareOnly: prepare, quoteToken: quote.token,
                    ...(guided ? { contentVersion: approved?.version, approvedPrompt: submitPrompt } : {}),
                    ...(billingResolution.billing?.source === "user" ? { imageBilling: billingResolution.billing } : {}),
                  });
                }}>
                  {(!guided || review.step === "describe") && <>
                  <label htmlFor="generation-prompt" className={styles.inputLabel}>{guided ? (review.vi ? "Chủ đề hoặc nội dung có sẵn" : "Topic or existing content") : t("promptLabel")}</label>
                  <div className={styles.promptBox}>
                    <textarea id="generation-prompt" rows={4} value={generation.prompt} disabled={locked || !!review.busy} placeholder={t("promptPlaceholder")} aria-describedby="prompt-help prompt-count"
                      onChange={event => generation.setPrompt(limitPrompt(event.target.value))} />
                    <div className={styles.promptTools}>{!artifactId && <Button type="button" variant="ghost" size="sm" disabled={locked || !generation.prompt.trim()} onClick={() => void generation.enhance()}>{busy === "enhance" ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <WandSparkles />}{t("enhance")}</Button>}<span id="prompt-count">{promptLength(generation.prompt).toLocaleString("en-US")} / {PROMPT_MAX_LENGTH.toLocaleString("en-US")}</span></div>
                  </div>
                  {generation.originalPrompt !== null && <Button type="button" variant="ghost" size="sm" className="mt-2" disabled={locked} onClick={generation.undoEnhance}>{t("undoEnhance")}</Button>}
                  <p id="prompt-help" className={styles.fieldHelp}>{guided ? (review.vi ? "Nếu đã có nội dung, đặt tiêu đề ở dòng đầu, kết thúc tên nhóm bằng dấu hai chấm và dùng gạch đầu dòng cho từng ý." : "Enter a topic or paste your copy. End headings with a colon and use bullets for items.") : s("promptHelp")}</p>
                  {guided && !review.sourceOnly && capability.providerMode === "mock" && <p className={styles.notice}>{review.vi ? "Chế độ thử nghiệm dùng dữ liệu mẫu để kiểm tra thao tác. Gemini chưa được gọi." : "Mock mode uses sample copy. Gemini is not called."}</p>}
                  {guided && <SourceInput review={review} locked={locked}>
                    {useGpti2Settings && <label>{t("aspectRatio")}
                      <select value={aspectRatio} onChange={e => setAspectRatio(e.target.value as AspectRatio)}>
                        {ASPECT_RATIOS.map(r => <option key={r.id} value={r.id}>{r.label} ({locale === "vi" ? r.descriptionVi : r.descriptionEn})</option>)}
                      </select>
                    </label>}
                  </SourceInput>}
                  </>}
                  {guided && review.step === "review" && <ReviewEditor review={review} locked={locked} onDesign={() => {
                    designFields.current?.scrollIntoView({block:"start"});
                    designFields.current?.focus({preventScroll:true});
                  }} />}
                  {guided && review.step === "result" && review.error && <p role="alert" className={styles.error}>{review.error}</p>}
                  {showDesign && <fieldset ref={designFields} tabIndex={-1} className={styles.designFields} disabled={review.busy === "approve"}>
                  {guided && artifactId && <DesignPlanner review={review} locked={locked} layouts={capability.layouts} styles={capability.styles}
                    project={projectId} artifact={artifactId} size={useGpti2Settings ? currentSize : undefined}
                    draft={generation.imageDraft} choose={selection => generation.setImageDraft({ prompt: generation.prompt, ...selection })} />}
                  <LayoutPicker suggestions={guided ? undefined : suggestions} layouts={capability.layouts} draft={generation.imageDraft} disabled={locked} onChange={generation.setImageDraft} />
                  <StylePicker options={capability.styles} value={generation.imageDraft.styleId} layout={generation.imageDraft.layoutId}
                    disabled={locked} onChange={styleId => generation.setImageDraft({ ...generation.imageDraft, styleId: styleId ?? "" })} />

                  {!guided && <div className={styles.inspiration}><p>{s("inspiration")}</p><div>{EXAMPLES.map(example => <button key={example} type="button" disabled={locked} onClick={() => generation.setPrompt(s(`examplePrompts.${example}`))}><span>{s(`examples.${example}`)}</span><ArrowUpRight size={13} /></button>)}</div></div>}

                  <div className={styles.destination}><label htmlFor="generation-target"><FileImage size={15} />{t("target")}</label>
                    <select id="generation-target" value={generation.targetId} disabled={locked} aria-describedby="destination-help" onChange={event => generation.setTargetId(event.target.value)}>
                      <option value="">{t("newFrame")}</option>
                      {generation.targetId && !images.some(image => image.id === generation.targetId) && <option value={generation.targetId} disabled>{t("targetUnavailable")}</option>}
                      {images.map(image => <option key={image.id} value={image.id} disabled={image.locks.content}>{image.altText || image.id}{image.locks.content ? ` · ${t("locked")}` : ""}</option>)}
                    </select>
                    <p id="destination-help" className={styles.fieldHelp}>{s("destinationHelp")}</p>
                  </div>

                  {!poster && billingControls}

                  {useGpti2Settings ? <div className={styles.optionsSection}>
                    <div className={styles.optionGroup}>
                      <label className={styles.optionLabel} htmlFor="generation-aspect-ratio">{t("aspectRatio")}</label>
                      <select
                        id="generation-aspect-ratio"
                        className={styles.optionSelect}
                        value={aspectRatio}
                        disabled={locked}
                        onChange={e => setAspectRatio(e.target.value as AspectRatio)}
                      >
                        {ASPECT_RATIOS.map(r => (
                          <option key={r.id} value={r.id}>
                            {r.label} ({locale === "vi" ? r.descriptionVi : r.descriptionEn})
                          </option>
                        ))}
                      </select>
                    </div>

                    <div className={styles.optionGroup}>
                      <span id="generation-resolution-label" className={styles.optionLabel}>{t("resolution")}</span>
                      <div className={styles.optionPills} role="group" aria-labelledby="generation-resolution-label">
                        {RESOLUTION_TIERS.map(res => {
                          const dim = getImageDimensions(aspectRatio, res.id);
                          return (
                            <button
                              key={res.id}
                              type="button"
                              className={styles.optionPill}
                              aria-pressed={resolution === res.id}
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
                      <span id="generation-quality-label" className={styles.optionLabel}>{t("quality")}</span>
                      <div className={styles.optionPills} role="group" aria-labelledby="generation-quality-label">
                        {QUALITY_OPTIONS.map(q => {
                          const price = generationPricing?.generate(currentSize, q.id);
                          return (
                            <button
                              key={q.id}
                              type="button"
                              className={styles.optionPill}
                              aria-pressed={quality === q.id}
                              disabled={locked}
                              onClick={() => setQuality(q.id)}
                              title={locale === "vi" ? q.detailVi : q.detailEn}
                            >
                              <span>{locale === "vi" ? q.labelVi : q.labelEn}</span>
                              {price !== undefined && <span className={styles.pillPrice}>({formatPriceVnd(price)})</span>}
                            </button>
                          );
                        })}
                      </div>
                    </div>

                    {estimate !== undefined && <div className={styles.priceEstimateRow}>
                      <div className={styles.priceEstimateLabel}>
                        <Coins size={15} />
                        <span>{t("estimatedPrice")}</span>
                      </div>
                      <span className={styles.priceEstimateValue}>
                        {formatPriceVnd(estimate)}
                      </span>
                      <span className={styles.fieldHelp}>{t("priceNote")}</span>
                    </div>}
                  </div> : <p className={styles.fieldHelp}>{billingText.providerDefaults}</p>}

                  {generation.actionError && <p role="alert" className={styles.error}>{t(generation.actionError)}</p>}
                  {generation.draftError && <div className={styles.error} role="alert"><p>{t("draftSaveFailed")}</p><Button type="button" size="sm" variant="outline" onClick={generation.retrySavePrompt}>{t("retry")}</Button></div>}
                  {unresolved && <p role="status" className={styles.notice}>{t("unconfirmed")}</p>}
                  {(generation.actionError === "sessionExpired" || pollError === "sessionExpired") && <Button asChild variant="outline" className="mt-4"><Link href={`/login?next=${encodeURIComponent(`/projects/${projectId}/generate`)}`}>{t("login")}</Link></Button>}
                  {!unresolved && !pending && <QuoteSummary quote={quote} />}
                  <div className={styles.submitArea}>
                    <Button
                      type="submit"
                      data-testid="content-generate"
                      disabled={!canGenerate}
                      className={styles.generateButton}
                      aria-label={quote.credits ? submitLabel + " · " + quote.credits : submitLabel}
                    >
                      {busy === "generate" || waiting ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <Sparkles />}
                      <span>{submitLabel}</span>
                      {quote.credits && <span className={styles.buttonPriceBadge}>· {quote.credits}</span>}
                      {estimate !== undefined && <span className={styles.buttonPriceBadge} aria-hidden="true">· {formatPriceVnd(estimate)}</span>}
                    </Button>
                    {hasResult && <Button type="button" variant="outline" className={styles.viewResult} aria-controls="result-heading" onClick={focusResult}><ArrowDown />{t("viewResult")}</Button>}
                  </div>
                  </fieldset>}
                </form>

              </section>

              <section className={styles.resultPanel} data-preview={showPreview} aria-label={showPreview ? (review.vi ? "Xem trước nội dung" : "Copy preview") : undefined} aria-labelledby={showPreview ? undefined : "result-heading"} aria-busy={pending && !pollError}>
                {showPreview && <ContentPreview review={review} design={[
                    capability.layouts?.find(l => l.id === generation.imageDraft.layoutId)?.[locale] ?? (review.vi ? "Bố cục tự do" : "Free layout"),
                    capability.styles?.find(s => s.id === generation.imageDraft.styleId)?.[locale] ?? (review.vi ? "Phong cách tự do" : "Free style"),
                    useGpti2Settings && aspectRatio
                  ].filter(Boolean).join(" · ")} />}
                <div hidden={showPreview}>
                <div className={styles.resultHeading}><h2 id="result-heading" ref={resultHeading} tabIndex={-1}>{s("result")}</h2><span className={styles.statusBadge} data-status={status}><i />{s(`status.${status}`)}</span></div>
                {artifactId && generation.sessionReady && <ImageVersionStrip history={history}
                  pending={pending || edit.pending || edit.busy === "uploading" || edit.busy === "submitting"} onSelect={() => setOpenedEdit(null)} />}
                {!poster && <ChargeReceipt jobId={job?.jobId} charge={job?.creditCharge} />}
                {resultAsset && !poster ? <GeneratedResult
                  key={visibleVersion?.versionId ?? resultAsset}
                  vi={review.vi}
                  currentJob={isEditedResult ? undefined : job ?? undefined}
                  historyJobId={isEditedResult ? undefined : visibleVersion?.jobId}
                  historyVersion={visibleVersion?.versionId}
                  assetId={resultAsset}
                  applied={visibleVersion ? target?.imageVersionId === visibleVersion.versionId && target.assetId === visibleVersion.assetId : generation.applied || !job}
                  canApply={visibleVersion ? Boolean(target && !target.locks.content) : Boolean(!isEditedResult && job && generation.targetId === job.targetId)}
                  showApply={!isEditedResult || Boolean(visibleVersion && target && !target.locks.content)}
                  busy={busy !== null || pending}
                  applyError={generation.actionError ? t(generation.actionError) : undefined}
                  onApply={() => generation.apply(visibleVersion)}
                  onReloadDocument={versionConflict ? generation.reloadDocument : undefined}
                />
                  : <div className={styles.previewStage}>
                    <span className={styles.previewIcon} aria-hidden="true">{pending && !pollError ? <LoaderCircle className="animate-spin motion-reduce:animate-none" size={25} /> : <ImageIcon size={28} strokeWidth={1.5} />}</span>
                    <h3 role="status">{statusTitle}</h3>
                    <p>{statusHelp}</p>
                    {retryStatus}
                  </div>}
                {job?.compiledPrompt && job.status === "succeeded" && job.resultAssetId === resultAsset &&
                  <ModelPrompt key={job.jobId} text={job.compiledPrompt} vi={review.vi} />}
                {savedDocument && <SavedDocumentExport key={`export:${generation.sessionScope}`} document={savedDocument} disabled={busy === "apply"} />}
                {artifactId && generation.sessionOwnerId && <div key={generation.sessionOwnerId}
                  className={generation.sessionReady ? "contents" : undefined} hidden={!generation.sessionReady}>
                  <ImageEditForm edit={edit} selectedVersion={visibleVersion} versions={history.items} assetId={resultAsset}
                    capability={capability} editPriceVnd={platformPricing?.edit}
                    layouts={capability.layouts} generatedAssetId={job?.resultAssetId} generatedDraft={attempt ?? undefined}
                    platformAvailable={capability.status === "ready" && (capability.imageEdit?.available ?? platformAvailable)}
                    providers={editProviders} credentials={credentials.state}
                    onManageCredentials={canManage ? manageKeys : undefined} onRetryCredentials={credentials.retry}
                    onDraftDirtyChange={setEditDraftDirty}
                    onViewResult={() => {
                      if (!editedJob?.resultAssetId) return;
                      if (editedJob.versionId) history.select(editedJob.versionId, true);
                      if (editedJob.versionId && history.items.some(version => version.versionId === editedJob.versionId)) {
                        setOpenedEdit(null);
                      } else setOpenedEdit({ editJobId: editedJob.jobId, sessionScope: generation.sessionScope, generationJobId: job?.jobId });
                      focusResult();
                    }} />
                </div>}
                {hasResult && (failed || pollError) && <div className={styles.notice} role="status"><strong>{statusTitle}</strong><p>{statusHelp}</p>{retryStatus}</div>}
                {capability.status === "loading" && <p className={styles.notice}>{tc("loading")}</p>}
                {capability.status === "error" && <div className={styles.notice}>
                  <p role="alert">{tc("loadFailed")}</p>
                  <Button type="button" variant="ghost" size="sm" onClick={capability.retry}>{tc("retryStudio")}</Button>
                </div>}
                {capability.status === "ready" && !isMock && <p className={styles.notice}>{tc("current", { mode: tc(`mode.${capability.providerMode ?? "unknown"}`) })}</p>}
                {generationLocked && !unresolved && <p role="status" className={styles.notice}>{tc("unavailableLock")}</p>}
                {isMock && <p className={styles.notice}>{t("mockNotice")}</p>}
                </div>
              </section>
            </div>
          </Content>}
    </div>
  </div>;
}
