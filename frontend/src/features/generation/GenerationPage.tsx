"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { ArrowUpRight, Check, Coins, FileImage, FolderOpen, ImagePlus, Info, LoaderCircle, RefreshCw, Sparkles, WandSparkles } from "lucide-react";
import { Brand } from "@/components/common/Brand";
import { Button } from "@/components/ui/button";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { useImageGeneration } from "./useImageGeneration";
import { useImageVersions } from "./useImageVersions";
import { ImageVersionStrip } from "./ImageVersionStrip";
import { ImageEditForm } from "./ImageEditForm";
import { useImageEdit } from "./useImageEdit";
import { useCapability } from "@/features/images/useCapability";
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

type GenerationPageProps = {
  projectId: string;
  initialTargetId?: string;
  artifactId?: string;
  initialPrompt?: string;
  embedded?: boolean;
  initialProject?: Project;
  initialArtifact?: Artifact;
  initialDocument?: DocumentSpec;
  onArtifactChanged?: (id: string, change: { revision: number; prompt: string }) => void;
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
  const generation = useImageGeneration(projectId, initialTargetId, artifactId, initialPrompt, { project: initialProject, artifact: initialArtifact, document: initialDocument });
  const capability = useCapability();
  const { job, attempt, busy, pollError, loading, loadError } = generation;
  const waiting = Boolean(attempt?.jobId && (!job || job.status === "queued" || job.status === "running"));
  const unresolved = Boolean(attempt && !attempt.jobId);
  const generationLocked =
    capability.status === "ready" && capability.providerMode === "unavailable";
  const locked = Boolean(busy || waiting || pollError || unresolved || !generation.sessionReady || generationLocked);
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
  const canGenerate = generation.sessionReady && Boolean(generation.prompt.trim()) && generation.prompt.length <= 2000 && !busy && !waiting && !pollError && !generationLocked;
  const status = pollError ? "interrupted" : pending ? "creating" : hasResult ? "ready" : "empty";
  const failed = job?.status === "failed" || job?.status === "cancelled";
  const failedCode = failed && knownGenerationErrorCodes.find(code => code === job.errorCode) || undefined;
  const failureTitle = failedCode
    ? getPromptErrorTitle(failedCode, generation.prompt, t(`errorCodes.${failedCode}`))
    : t(`statuses.${job?.status ?? "failed"}`);
  const failureDetail = getPromptErrorDescription(failedCode, generation.prompt, job?.error) || s("emptyHelp");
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
      onArtifactChanged?.(artifactId, { revision, prompt: generation.prompt });
    }
  }, [onArtifactChanged, artifactId, revision, generation.prompt, generation.promptDirty, loading]);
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
                <form onSubmit={event => { event.preventDefault(); if (canGenerate) void generation.generate({ size: currentSize, quality }); }}>
                  <label htmlFor="generation-prompt" className={styles.inputLabel}>{t("promptLabel")}</label>
                  <div className={styles.promptBox}>
                    <textarea id="generation-prompt" rows={9} value={generation.prompt} maxLength={2000} disabled={locked} placeholder={t("promptPlaceholder")} aria-describedby="prompt-help prompt-count"
                      onChange={event => generation.setPrompt(event.target.value)} />
                    <div className={styles.promptTools}><Button type="button" variant="ghost" size="sm" disabled={locked || !generation.prompt.trim()} onClick={() => void generation.enhance()}>{busy === "enhance" ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <WandSparkles />}{t("enhance")}</Button><span id="prompt-count">{generation.prompt.length.toLocaleString("en-US")} / 2,000</span></div>
                  </div>
                  {generation.originalPrompt !== null && <Button type="button" variant="ghost" size="sm" className="mt-2" disabled={locked} onClick={generation.undoEnhance}>{t("undoEnhance")}</Button>}
                  <p id="prompt-help" className={styles.fieldHelp}>{s("promptHelp")}</p>

                  <div className={styles.inspiration}><p>{s("inspiration")}</p><div>{EXAMPLES.map(example => <button key={example} type="button" disabled={locked} onClick={() => generation.setPrompt(s(`examplePrompts.${example}`))}><span>{s(`examples.${example}`)}</span><ArrowUpRight size={13} /></button>)}</div></div>

                  <div className={styles.destination}><label htmlFor="generation-target"><FileImage size={15} />{t("target")}</label>
                    <select id="generation-target" value={generation.targetId} disabled={locked} aria-describedby="destination-help" onChange={event => generation.setTargetId(event.target.value)}>
                      <option value="">{t("newFrame")}</option>
                      {generation.targetId && !images.some(image => image.id === generation.targetId) && <option value={generation.targetId} disabled>{t("targetUnavailable")}</option>}
                      {images.map(image => <option key={image.id} value={image.id} disabled={image.locks.content}>{image.altText || image.id}{image.locks.content ? ` · ${t("locked")}` : ""}</option>)}
                    </select>
                    <p id="destination-help" className={styles.fieldHelp}>{s("destinationHelp")}</p>
                  </div>

                  <div className={styles.optionsSection}>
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
                              title={q.detailVi}
                            >
                              <span>{q.labelVi.replace(/\s*\(\d+đ\)/, "")}</span>
                              <span className={styles.pillPrice}>({formatPriceVnd(price)})</span>
                            </button>
                          );
                        })}
                      </div>
                    </div>

                    <div className={styles.priceEstimateRow}>
                      <div className={styles.priceEstimateLabel}>
                        <Coins size={15} />
                        <span>{t("estimatedPrice")}</span>
                      </div>
                      <span className={styles.priceEstimateValue}>
                        {formatPriceVnd(getImagePriceVnd(currentSize, quality))}
                      </span>
                    </div>
                  </div>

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
                      <span className={styles.buttonPriceBadge} aria-hidden="true">· {formatPriceVnd(getImagePriceVnd(currentSize, quality))}</span>
                    </Button>
                    <span><Check size={12} />{s("oneImage")}</span>
                  </div>
                </form>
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
                    disabled={generationLocked} onViewResult={() => {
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
                {capability.status === "error" && <p role="alert" className={styles.notice}>{tc("loadFailed")}</p>}
                {capability.status === "ready" && <p className={styles.notice}>{tc("current", { mode: tc(`mode.${capability.providerMode ?? "unknown"}`) })}</p>}
                {generationLocked && <p role="status" className={styles.notice}>{tc("unavailableLock")}</p>}
                {isMock && <p className={styles.notice}>{t("mockNotice")}</p>}
                <div className={styles.previewCaption}><Sparkles size={12} />{s("poweredBy")}</div>
              </section>
            </div>
          </main>}
    </div>
  </div>;
}
