"use client";

import Link from "next/link";
import { flushSync } from "react-dom";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { ArrowDown, ArrowUpRight, Coins, FileImage, FolderOpen, Image as ImageIcon, LoaderCircle, RefreshCw, Sparkles, WandSparkles } from "lucide-react";
import { Brand } from "@/components/common/Brand";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/common/Modal";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { designPreparationErrors, useImageGeneration } from "./useImageGeneration";
import { DesignPreview } from "./DesignPreview";
import { useDesignSuggestions } from "./useDesignSuggestions";
import { useQuickSettings } from "./quickSettings";
import { GuidedPanel } from "./planning/GuidedPanel";
import { LayoutPicker } from "./LayoutPicker";
import { StylePicker } from "./StylePicker";
import type { ImageDraft } from "./layoutPrompt";
import { promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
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
  const savedDocument = generation.sessionReady &&
    generation.document?.elements.some(element => element.kind !== "image" || element.assetId)
    ? generation.document : undefined;
  const waiting = Boolean(attempt?.jobId && (!job || job.status === "queued" || job.status === "running"));
  const unresolved = Boolean(attempt && !attempt.jobId);
  const accountScope = generation.accountScopeKey;
  const suggestions = useDesignSuggestions({
    projectId, accountScope, locale, prompt: generation.prompt, layouts: capability.layouts, styles: capability.styles,
  });
  const { aspectRatio, resolution, quality, selected, update } = useQuickSettings(generation.sessionReady ? generation.sessionOwnerId : null, projectId, artifactId);
  const [manager, setManager] = useState<{ scope: string; provider: ImageProvider } | null>(null);
  const privateProviders = capability.byokProviders ?? NO_PERSONAL_PROVIDERS;
  const hasPrivateProviders = privateProviders.length > 0;
  const editProviders = capability.imageEdit?.byokProviders ?? NO_PERSONAL_PROVIDERS;
  const credentials = useImageCredentials(accountScope, hasPrivateProviders || editProviders.length > 0);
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
  const showEstimate = displayedBilling.source === "platform" && capability.providerMode === "real";
  const canManage = credentials.visible && (hasPrivateProviders || editProviders.length > 0);
  const managerProvider = manager && manager.scope === accountScope && canManage ? manager.provider : null;
  const [reviewScope, setReviewScope] = useState<{scope: string; active: boolean}>();
  const reviewKey = generation.sessionReady && generation.sessionOwnerId && artifactId
    ? `infocraft:guided:${generation.sessionOwnerId}:${projectId}:${artifactId}` : null;
  useEffect(() => {
    if (!accountScope || !reviewKey) return;
    let current = true;
    queueMicrotask(() => {
      try {
        if (current && sessionStorage.getItem(reviewKey) === "active") {
          setReviewScope({scope:accountScope, active:true});
        }
      } catch { /* The review can still be opened manually without browser storage. */ }
    });
    return () => { current = false; };
  }, [accountScope, reviewKey]);
  function switchReview(active: boolean) {
    if (!accountScope) return;
    setReviewScope({scope:accountScope, active});
    if (!reviewKey) return;
    try {
      if (active) sessionStorage.setItem(reviewKey, "active");
      else sessionStorage.removeItem(reviewKey);
    } catch { /* Keep the selection in memory. */ }
  }
  const [guidedState, setGuidedState] = useState<NavigationState>({dirty:false, busy:false});
  const hasGuided = Boolean(artifactId && accountScope && reviewScope?.scope === accountScope);
  const guided = hasGuided && reviewScope?.active;
  const generationLocked = !platformAvailable && !showBilling;
  const locked = Boolean(busy || waiting || pollError || unresolved || !generation.sessionReady || (!guided && generationLocked) || guidedState.busy);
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
        update({ selected: { ...selected, credentialId: null } });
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
  const navigationDirty = guidedState.dirty || generation.promptDirty || editDraftDirty || posterState.dirty;
  const navigationBusy = Boolean(guidedState.busy || posterState.busy || busy || edit.busy === "uploading" || edit.busy === "submitting");
  const editedJob = edit.job?.status === "succeeded" ? edit.job : undefined;
  const history = useImageVersions(projectId, artifactId, generation.sessionScope, job?.versionId, editedJob?.versionId);
  const selectedVersion = history.selected;
  const [openedEdit, setOpenedEdit] = useState<{ editJobId: string; sessionScope: number | null; generationJobId?: string } | null>(null);
  const openedEditAsset = openedEdit?.sessionScope === generation.sessionScope && openedEdit?.generationJobId === job?.jobId &&
    openedEdit?.editJobId === editedJob?.jobId ? editedJob?.resultAssetId : undefined;
  const visibleVersion = openedEditAsset ? history.items.find(version => version.versionId === editedJob?.versionId) : selectedVersion;
  const target = images.find(image => image.id === generation.targetId);
  const currentSize = getImageDimensions(aspectRatio, resolution);
  const frozen = waiting || unresolved ? attempt : null;
  const estimate = showEstimate
    ? formatPriceVnd(getImagePriceVnd(frozen?.size ?? currentSize, QUALITY_OPTIONS.find(option => option.id === frozen?.quality)?.id ?? quality))
    : null;
  const fee = displayedBilling.source === "user"
    ? t("quick.providerFee", { provider: labels.providers[displayedBilling.provider] })
    : estimate;
  const submitLabel = busy === "generate" ? t("submitting") : waiting ? s("creating")
    : unresolved ? t("retryRequest") : job ? t("quick.again") : t("quick.generate");
  const savedAsset = generation.document?.elements.flatMap(element => element.kind === "image" && element.assetId ? [element.assetId] : [])[0];
  const fallbackAsset = job?.status === "succeeded" && !pollError ? job.resultAssetId : !job && !waiting && busy !== "generate" ? savedAsset : undefined;
  const editFallback = !job || job.status !== "succeeded" ? editedJob?.resultAssetId : undefined;
  const resultAsset = generation.sessionReady ? openedEditAsset ?? visibleVersion?.assetId ?? editFallback ?? fallbackAsset : undefined;
  const isEditedResult = Boolean(openedEditAsset || visibleVersion?.operation === "edit" || (!visibleVersion && editFallback));
  const hasResult = Boolean(resultAsset);
  const pending = waiting || busy === "generate";
  const styleAvailable = !generation.imageDraft.styleId ||
    capability.styles?.some(item => item.id === generation.imageDraft.styleId);
  const tooLong = promptLength(generation.prompt) > PROMPT_MAX_LENGTH;
  const design = capability.layouts?.find(item => item.id === generation.imageDraft.layoutId);
  const designAvailable = (!generation.imageDraft.layoutId || Boolean(design)) &&
    (!generation.imageDraft.variantId || design?.variants?.some(item => item.id === generation.imageDraft.variantId));
  const canGenerate = (unresolved || (capability.status === "ready" && designAvailable)) && (styleAvailable || unresolved) && generation.sessionReady && !busy && !waiting && !pollError &&
    (unresolved || (Boolean(generation.prompt.trim()) && promptLength(generation.prompt) <= PROMPT_MAX_LENGTH && selectedAvailable && !generation.billingError));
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
  const statusHelp = pollError ? t(pollError) : pending ? t("waitingHelp") : unknownOutcome ? t("providerOutcomeUnknownHelp") : personalResultFailure ? t("personalResultUnavailableHelp") : failed ? failureDetail : s("emptyHelp");
  const retryStatus = (pollError || unknownOutcome) && <Button type="button" size="sm" variant="outline" onClick={generation.retryPolling}><RefreshCw />{t("checkStatus")}</Button>;
  const versionConflict = visibleVersion && generation.actionError === "imageHistory.conflict";
  const Content = embedded ? "div" : "main";
  const StudioTitle = embedded ? "h2" : "h1";

  function focusResult() {
    resultHeading.current?.focus({ preventScroll: true });
    resultHeading.current?.scrollIntoView?.({ block: "start" });
  }

  const flushBeforeLeave = guidedState.dirty || editDraftDirty || posterState.dirty ? undefined : generation.flush;
  useLayoutEffect(() => {
    onNavigationStateChange?.({ dirty: navigationDirty, busy: navigationBusy, flush: flushBeforeLeave });
    return () => onNavigationStateChange?.({ dirty: false, busy: false });
  }, [onNavigationStateChange, navigationDirty, navigationBusy, flushBeforeLeave]);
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
    if (attempt?.imageBilling && accountScope) update({ selected: attempt.imageBilling });
    void generation.generate();
  }

  const billingControls = <>
    {showBilling && <div ref={billingBlock} tabIndex={-1} className={styles.optionsSection}>
      <ImageBillingSelect
        value={displayedBilling}
        onChange={value => {
          if (!accountScope) return;
          generation.clearBillingError();
          update({ selected: value });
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
        <div className={styles.headerActions}><LanguageSwitcher /><ThemeSwitcher /></div>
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
                canGenerate={Boolean(generation.sessionReady && !busy && !waiting && !pollError && (unresolved || (selectedAvailable && !generation.billingError)))}
                onGenerate={background => {
                  if (unresolved) { retryGeneration(); return; }
                  void generation.generate({
                    background,
                    ...(useGpti2Settings ? { size: "768x1024", quality } : {}),
                    ...(billingResolution.billing?.source === "user" ? { imageBilling: billingResolution.billing } : {}),
                  });
                }}
                billing={<>{billingControls}
                  {useGpti2Settings ? <div className={styles.optionsSection}>
                    <label className={styles.optionLabel}>{t("quality")} · 768 × 1024
                      <select className={styles.optionSelect} value={quality} disabled={locked} onChange={e => update({ quality: e.target.value as ImageQuality })}>
                        {QUALITY_OPTIONS.map(q => <option key={q.id} value={q.id}>
                          {(locale === "vi" ? q.labelVi : q.labelEn).replace(/\s*\(\d+đ\)/, "")}
                          {showEstimate && " · " + formatPriceVnd(getImagePriceVnd("768x1024", q.id))}
                        </option>)}
                      </select>
                    </label>
                  </div> : <p className={styles.fieldHelp}>{billingText.providerDefaults}</p>}
                  {generationLocked && <p className={styles.notice}>{tc("unavailableLock")}</p>}
                </>}
                status={<>
                  {(failed || pollError || pending || unknownOutcome) && <div role="status" className={styles.notice}><strong>{statusTitle}</strong><p>{statusHelp}</p>{retryStatus}</div>}
                  {unresolved && <p role="status" className={styles.notice}>{t("unconfirmed")}</p>}
                  {isMock && <p className={styles.notice}>{t("mockNotice")}</p>}
                </>} />
            </div>}
            <div className={styles.body} hidden={poster}>
              <section ref={promptPanel} tabIndex={-1} className={styles.promptPanel} aria-labelledby="prompt-heading">
                <h2 id="prompt-heading" className={styles.panelHeading}>{s("promptHeading")}</h2>
                {artifactId && accountScope && <div className={posterStyles.switcher + " mb-4"} role="group" aria-label={s("promptHeading")}>
                  <button type="button" aria-pressed={!guided} onClick={() => switchReview(false)}>{t("guided.quick")}</button>
                  <button type="button" aria-pressed={Boolean(guided)} onClick={() => switchReview(true)}>{t("guided.review")}</button>
                </div>}
                <form onSubmit={event => {
                  event.preventDefault();
                  if (guided || !canGenerate) return;
                  suggestions.cancelPending();
                  if (unresolved) {
                    retryGeneration();
                    return;
                  }
                  void generation.generate({
                    locale,
                    ...(useGpti2Settings ? { size: currentSize, quality } : {}),
                    ...(billingResolution.billing?.source === "user" ? { imageBilling: billingResolution.billing } : {}),
                  });
                }}>
                  <label htmlFor="generation-prompt" className={styles.inputLabel}>{t("promptLabel")}</label>
                  <div className={styles.promptBox}>
                    <textarea id="generation-prompt" rows={4} value={generation.prompt} disabled={locked} placeholder={t("promptPlaceholder")} aria-describedby="prompt-help prompt-count"
                      onBlur={() => void generation.flush()} onChange={event => generation.setPrompt(event.target.value)} />
                    <div className={styles.promptTools}><Button type="button" variant="ghost" size="sm" disabled={locked || !generation.prompt.trim() || tooLong} onClick={() => void generation.enhance()}>{busy === "enhance" ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <WandSparkles />}{t("enhance")}</Button><span id="prompt-count">{promptLength(generation.prompt).toLocaleString("en-US")} / {PROMPT_MAX_LENGTH.toLocaleString("en-US")}</span></div>
                  </div>
                  {tooLong && <p role="alert" className={styles.error}>{t("guided.promptLimit")}</p>}
                  {generation.originalPrompt !== null && <Button type="button" variant="ghost" size="sm" className="mt-2" disabled={locked} onClick={generation.undoEnhance}>{t("undoEnhance")}</Button>}
                  <p id="prompt-help" className={styles.fieldHelp}>{s("promptHelp")}</p>
                  {generation.actionError && <p role="alert" className={styles.error}>{t(generation.actionError)}</p>}
                  {generation.draftError && <div className={styles.error} role="alert"><p>{t("draftSaveFailed")}</p><Button type="button" size="sm" variant="outline" onClick={generation.retrySavePrompt}>{t("retry")}</Button></div>}
                  {!guided && <>
                  <LayoutPicker suggestions={suggestions} layouts={capability.layouts} draft={generation.imageDraft} disabled={locked} onChange={generation.setImageDraft} />
                  <StylePicker options={capability.styles} value={generation.imageDraft.styleId} layout={generation.imageDraft.layoutId}
                    disabled={locked} onChange={styleId => generation.setImageDraft({ ...generation.imageDraft, styleId: styleId ?? "" })} />

                  {capability.layouts?.length && capability.styles?.length ? <DesignPreview
                    key={aspectRatio} ratio={aspectRatio} value={generation.imageDraft} disabled={locked} accountScope={accountScope}
                    layouts={capability.layouts} styles={capability.styles}
                    onChange={choice => {
                      suggestions.cancelPending();
                      generation.setImageDraft({ prompt: generation.prompt, ...choice });
                    }} /> : null}

                  {!embedded && <>
                    <div className={styles.inspiration}><p>{s("inspiration")}</p><div>{EXAMPLES.map(example => <button key={example} type="button" disabled={locked} onClick={() => generation.setPrompt(s(`examplePrompts.${example}`))}><span>{s(`examples.${example}`)}</span><ArrowUpRight size={13} /></button>)}</div></div>

                    <div className={styles.destination}><label htmlFor="generation-target"><FileImage size={15} />{t("target")}</label>
                      <select id="generation-target" value={generation.targetId} disabled={locked} aria-describedby="destination-help" onChange={event => generation.setTargetId(event.target.value)}>
                        <option value="">{t("newFrame")}</option>
                        {generation.targetId && !images.some(image => image.id === generation.targetId) && <option value={generation.targetId} disabled>{t("targetUnavailable")}</option>}
                        {images.map(image => <option key={image.id} value={image.id} disabled={image.locks.content}>{image.altText || image.id}{image.locks.content ? ` · ${t("locked")}` : ""}</option>)}
                      </select>
                      <p id="destination-help" className={styles.fieldHelp}>{s("destinationHelp")}</p>
                    </div>
                  </>}

                  {!poster && billingControls}

                  {useGpti2Settings ? <div className={styles.optionsSection}>
                    <div className={styles.optionGroup}>
                      <label className={styles.optionLabel} htmlFor="generation-aspect-ratio">{t("aspectRatio")}</label>
                      <select
                        id="generation-aspect-ratio"
                        className={styles.optionSelect}
                        value={aspectRatio}
                        disabled={locked}
                        onChange={e => update({ aspectRatio: e.target.value as AspectRatio })}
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
                              onClick={() => update({ resolution: res.id })}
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
                          const price = getImagePriceVnd(currentSize, q.id);
                          return (
                            <button
                              key={q.id}
                              type="button"
                              className={styles.optionPill}
                              aria-pressed={quality === q.id}
                              disabled={locked}
                              onClick={() => update({ quality: q.id })}
                              title={locale === "vi" ? q.detailVi : q.detailEn}
                            >
                              <span>{(locale === "vi" ? q.labelVi : q.labelEn).replace(/\s*\(\d+đ\)/, "")}</span>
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
                        {estimate}
                      </span>
                    </div>}
                  </div> : <p className={styles.fieldHelp}>{billingText.providerDefaults}</p>}

                  {unresolved && <p role="status" className={styles.notice}>{t("unconfirmed")}</p>}
                  {(generation.actionError === "sessionExpired" || pollError === "sessionExpired") && <Button asChild variant="outline" className="mt-4"><Link href={`/login?next=${encodeURIComponent(`/projects/${projectId}/generate`)}`}>{t("login")}</Link></Button>}
                  <div className={styles.submitArea}>
                    {displayedBilling.source === "user" && <p id="quick-fee" className={styles.fieldHelp}>{fee}</p>}
                    <Button
                      type="submit"
                      disabled={!canGenerate}
                      className={styles.generateButton}
                      aria-label={submitLabel}
                      aria-describedby={fee ? "quick-fee" : undefined}
                    >
                      {busy === "generate" || waiting ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <Sparkles />}
                      <span>{submitLabel}</span>
                      {estimate && <span id="quick-fee" className={styles.buttonPriceBadge}>· {estimate}</span>}
                    </Button>
                    {hasResult && <Button type="button" variant="outline" className={styles.viewResult} aria-controls="result-heading" onClick={focusResult}><ArrowDown />{t("viewResult")}</Button>}
                  </div>
                  </>}
                </form>

              </section>

              {hasGuided && artifactId && <section className={styles.resultPanel} hidden={!guided} aria-busy={guidedState.busy}>
                <GuidedPanel key={accountScope} accountScope={accountScope} projectId={projectId} artifactId={artifactId} locale={locale} prompt={generation.prompt}
                  flush={generation.flush} locked={Boolean(busy || pending || unresolved || pollError)} onState={setGuidedState} />
              </section>}
              <section hidden={guided} className={styles.resultPanel} aria-labelledby="result-heading" aria-busy={pending && !pollError}>
                <div className={styles.resultHeading}><h2 id="result-heading" ref={resultHeading} tabIndex={-1}>{s("result")}</h2><span className={styles.statusBadge} data-status={status}><i />{s(`status.${status}`)}</span></div>
                {artifactId && generation.sessionReady && <ImageVersionStrip history={history}
                  pending={pending || edit.pending || edit.busy === "uploading" || edit.busy === "submitting"} onSelect={() => setOpenedEdit(null)} />}
                {resultAsset && !poster ? <GeneratedResult
                  key={visibleVersion?.versionId ?? resultAsset}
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
                {savedDocument && <SavedDocumentExport key={`export:${generation.sessionScope}`} document={savedDocument} disabled={busy === "apply"} />}
                {artifactId && generation.sessionOwnerId && <div key={generation.sessionOwnerId}
                  className={generation.sessionReady ? "contents" : undefined} hidden={!generation.sessionReady}>
                  <ImageEditForm edit={edit} selectedVersion={visibleVersion} versions={history.items} assetId={resultAsset}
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
              </section>
            </div>
          </Content>}
    </div>
  </div>;
}
