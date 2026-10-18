"use client";

import { useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import * as Dialog from "@radix-ui/react-dialog";
import { AnimatePresence, MotionConfig, motion, useReducedMotion } from "motion/react";
import { ArrowLeft, ArrowRight, Check, Download, ImagePlus, Layers3, LoaderCircle, RefreshCw, ShieldCheck, SlidersHorizontal, Sparkles, WandSparkles, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { useToast } from "@/components/ui/toast";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { useImageGeneration } from "./useImageGeneration";
import { createTimedRequest } from "@/lib/api/request";

export function GenerationPage({ projectId, initialTargetId }: { projectId: string; initialTargetId?: string }) {
  const t = useTranslations("generation");
  const reduceMotion = useReducedMotion();
  const generation = useImageGeneration(projectId, initialTargetId);
  const { job, attempt, busy, pollError, loading, loadError } = generation;
  const waiting = Boolean(attempt?.jobId && (!job || job.status === "queued" || job.status === "running"));
  const unresolved = Boolean(attempt && !attempt.jobId);
  const formLocked = Boolean(busy || waiting || pollError || unresolved);
  const isMock = attempt?.providerJobId?.startsWith("mock-") === true;
  const images = generation.document?.elements.filter(element => element.kind === "image") ?? [];
  const status = job?.status ?? "queued";
  const selectedTarget = images.find(image => image.id === generation.targetId);
  const transition = { duration: reduceMotion ? 0 : 0.3 };
  const pending = (waiting && !pollError) || busy === "generate";
  const resultState = pollError ? "interrupted" : waiting ? status : busy === "generate" ? "submitting" : job?.status ?? (unresolved ? "unconfirmed" : generation.actionError ? "error" : "empty");

  function submit(event: FormEvent) {
    event.preventDefault();
    void generation.generate();
  }

  return <MotionConfig reducedMotion="user">
    <div className="min-h-screen bg-background">
      <header className="border-b border-border bg-card/70">
        <div className="mx-auto flex max-w-[1600px] flex-wrap items-center justify-between gap-x-5 gap-y-3 px-4 py-3 sm:px-6 lg:px-8">
          <Link href="/projects" aria-label={t("backProjects")} className="inline-flex shrink-0 items-center gap-2.5 text-lg font-bold tracking-tight">
            <span className="flex size-9 items-center justify-center rounded-xl bg-primary text-primary-foreground"><Layers3 size={20} /></span>
            <span>Info<span className="text-primary">Craft</span></span>
          </Link>
          <nav aria-label={t("workspaceNav")} className="order-last flex w-full gap-2 border-t border-border pt-3 text-sm sm:order-none sm:w-auto sm:flex-1 sm:border-0 sm:pt-0">
            <span aria-current="page" className="inline-flex min-h-10 items-center gap-2 rounded-lg border border-primary/30 bg-primary/10 px-3 font-semibold text-primary"><Sparkles size={16} />{t("entry")}</span>
            <Link href="/projects" className="inline-flex min-h-10 items-center rounded-lg px-3 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring">{t("projectsNav")}</Link>
          </nav>
          <div className="flex items-center gap-2"><LanguageSwitcher /><ThemeSwitcher /></div>
        </div>
      </header>

      <main className="mx-auto max-w-[1440px] px-4 pb-12 pt-6 sm:px-6 lg:px-8 lg:pt-8">
        <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <h1 className="text-xl font-semibold tracking-tight sm:text-2xl">{t("workspaceTitle")}</h1>
            <p className="mt-1 max-w-2xl break-words text-sm leading-6 text-muted-foreground">{generation.project ? t("project", { name: generation.project.name }) : t("description")}</p>
          </div>
          <Button asChild variant="ghost" size="sm"><Link href={`/projects/${projectId}/edit`}><ArrowLeft />{t("backEditor")}</Link></Button>
        </div>

        {loading ? <div role="status" className="flex min-h-72 items-center justify-center gap-3 rounded-2xl border border-border bg-card p-6 text-muted-foreground"><LoaderCircle className="size-5 animate-spin motion-reduce:animate-none" />{t("loading")}</div>
          : loadError ? <section className="rounded-2xl border border-border bg-card p-6">
            <p role="alert" className="text-destructive">{t(loadError)}</p>
            <div className="mt-4 flex flex-wrap gap-3"><Button onClick={generation.refresh}>{t("retry")}</Button><Button asChild variant="outline"><Link href="/projects">{t("backProjects")}</Link></Button></div>
          </section>
          : <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
            <motion.section initial={{ opacity: 0, y: 12 }} animate={{ opacity: 1, y: 0 }} transition={transition}
              aria-labelledby="generation-prompt-heading" className="min-w-0 rounded-3xl border border-border bg-card p-4 shadow-sm sm:p-5">
              <div className="rounded-2xl border border-primary/25 bg-primary/10 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h2 id="generation-prompt-heading" className="text-sm font-semibold text-primary">{t("sourceHeading")}</h2>
                  <span className="text-xs text-muted-foreground">{t("eyebrow")}</span>
                </div>
                <div className="mt-3 flex items-center gap-3 rounded-xl border border-primary/40 bg-background/60 px-4 py-3">
                  <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-primary/15 text-primary"><Sparkles size={17} /></span>
                  <div className="min-w-0 flex-1"><p className="text-sm font-semibold">InfoCraft AI</p><p className="mt-0.5 text-xs leading-5 text-muted-foreground">{t("sourceHelp")}</p></div>
                  <Check size={17} className="shrink-0 text-primary" aria-hidden="true" />
                </div>
              </div>

              <form onSubmit={submit} className="mt-4 space-y-4">
                <div className="grid grid-cols-2 gap-1 rounded-xl border border-border bg-background p-1 text-xs sm:text-sm">
                  <span className="flex min-h-10 items-center justify-center gap-2 rounded-lg bg-primary px-2 text-center font-semibold text-primary-foreground"><ImagePlus size={16} className="shrink-0" />{t("createMode")}</span>
                  <Link href={`/projects/${projectId}/edit`} className="flex min-h-10 items-center justify-center rounded-lg px-2 text-center font-medium text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring">{t("editorMode")}</Link>
                </div>
                <div>
                  <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                    <label htmlFor="generation-prompt" className="text-sm font-medium">{t("promptLabel")}</label>
                    <span id="generation-prompt-count" className="text-xs tabular-nums text-muted-foreground">{generation.prompt.length} / 2,000</span>
                  </div>
                  <textarea id="generation-prompt" value={generation.prompt} maxLength={2000} rows={12} required disabled={formLocked}
                    placeholder={t("promptPlaceholder")} aria-describedby="generation-prompt-count"
                    onChange={event => generation.setPrompt(event.target.value)}
                    className="block min-h-64 w-full resize-y rounded-2xl border border-input bg-background/60 p-4 text-base leading-7 text-foreground outline-none transition-shadow placeholder:text-muted-foreground focus-visible:border-primary focus-visible:ring-2 focus-visible:ring-ring/30 disabled:opacity-60 sm:min-h-80 sm:text-sm lg:min-h-[22rem]" />
                </div>

                <div className="flex flex-wrap items-center gap-2">
                  <Button type="button" variant="outline" size="sm" disabled={formLocked || !generation.prompt.trim()} onClick={() => void generation.enhance()} className="text-xs">
                    {busy === "enhance" ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <WandSparkles />}{t("enhance")}
                  </Button>
                  <AnimatePresence initial={false}>
                    {generation.originalPrompt !== null && <motion.div key="undo" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={transition}>
                      <Button type="button" variant="ghost" size="sm" disabled={formLocked} onClick={generation.undoEnhance} className="text-xs">{t("undoEnhance")}</Button>
                    </motion.div>}
                  </AnimatePresence>
                </div>

                <Accordion type="multiple" className="border-b border-border">
                  <AccordionItem value="tips">
                    <AccordionTrigger className="py-3 text-xs text-muted-foreground">{t("promptTips")}</AccordionTrigger>
                    <AccordionContent className="space-y-3 pb-4 text-xs leading-6">
                      <p>{t("promptHelp")}</p>
                      <p>{t("enhanceHelp")}</p>
                      <p className="font-medium text-foreground">{t("examples")}</p>
                      <div className="flex flex-wrap gap-2">
                        {(["nature", "education", "technology"] as const).map(example => <Button key={example} type="button" variant="secondary" size="sm" disabled={formLocked}
                          className="max-w-full text-xs" onClick={() => generation.setPrompt(t(`examplePrompts.${example}`))}>{t(`exampleLabels.${example}`)}</Button>)}
                      </div>
                    </AccordionContent>
                  </AccordionItem>
                  <AccordionItem value="settings" className="border-t border-border">
                    <AccordionTrigger className="py-4">
                      <span className="flex min-w-0 items-center gap-3">
                        <SlidersHorizontal size={18} className="shrink-0 text-primary" />
                        <span className="min-w-0"><span className="block text-sm">{t("settingsHeading")}</span><span className="mt-1 block break-all text-xs font-normal leading-5 text-muted-foreground">{generation.targetId ? selectedTarget?.altText || generation.targetId : t("newFrame")}</span></span>
                      </span>
                    </AccordionTrigger>
                    <AccordionContent className="space-y-2 pb-4">
                      <label htmlFor="generation-target" className="block text-sm font-medium text-foreground">{t("target")}</label>
                      <select id="generation-target" value={generation.targetId} disabled={formLocked}
                        onChange={event => generation.setTargetId(event.target.value)} aria-describedby="generation-target-help"
                        className="min-h-11 w-full min-w-0 rounded-lg border border-input bg-background px-3 text-sm text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50">
                        <option value="" className="bg-popover text-popover-foreground">{t("newFrame")}</option>
                        {generation.targetId && !images.some(image => image.id === generation.targetId) && <option value={generation.targetId} disabled className="bg-popover text-popover-foreground">{t("targetUnavailable")}</option>}
                        {images.map(image => <option key={image.id} value={image.id} disabled={image.locks.content} className="bg-popover text-popover-foreground">{image.altText || image.id}{image.locks.content ? ` · ${t("locked")}` : ""}</option>)}
                      </select>
                      <p id="generation-target-help" className="text-xs leading-5">{generation.targetId ? t("targetHelp") : t("newFrameHelp")}</p>
                    </AccordionContent>
                  </AccordionItem>
                </Accordion>
                {!generation.targetId && <p className="text-xs leading-5 text-muted-foreground">{t("newFrameHelp")}</p>}

                <AnimatePresence initial={false}>
                  {unresolved && busy !== "generate" && <motion.p key="unconfirmed" initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={transition} role="status" className="rounded-xl bg-warning/10 p-3 text-sm leading-6 text-warning">{t("unconfirmed")}</motion.p>}
                </AnimatePresence>
                {generation.actionError === "sessionExpired" && <Button asChild variant="outline"><Link href={`/login?next=${encodeURIComponent(`/projects/${projectId}/generate`)}`}>{t("login")}</Link></Button>}
                <motion.div whileHover={reduceMotion ? undefined : { y: -2 }} whileTap={reduceMotion ? undefined : { scale: 0.99 }} transition={transition}>
                  <Button type="submit" size="lg" className="h-auto min-h-12 w-full whitespace-normal rounded-xl px-3 py-3 text-sm leading-6 shadow-sm sm:text-base" disabled={Boolean(busy || waiting || pollError) || !generation.prompt.trim() || generation.prompt.length > 2000}>
                    {busy === "generate" ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <Sparkles />}
                    {busy === "generate" ? t("submitting") : unresolved ? t("retryRequest") : job ? t("generateAgain") : t("generate")}
                  </Button>
                </motion.div>
                <p className="text-center text-xs leading-5 text-muted-foreground">{t("oneImage")}</p>
              </form>
            </motion.section>

            <motion.section initial={{ opacity: 0, y: 12 }} animate={{ opacity: 1, y: 0 }} transition={{ ...transition, delay: reduceMotion ? 0 : 0.08 }} aria-labelledby="generation-result-heading" aria-busy={Boolean(pending)} className="min-w-0 lg:sticky lg:top-6">
              <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
                <h2 id="generation-result-heading" className="text-lg font-semibold">{t("resultHeading")}</h2>
                {isMock && <span className="rounded-full border border-warning/20 bg-warning/10 px-3 py-1 text-xs font-medium text-warning">{t("mockBadge")}</span>}
              </div>
              {isMock && <p className="mb-4 rounded-xl bg-warning/10 p-3 text-xs leading-5 text-warning">{t("mockNotice")}</p>}
              <AnimatePresence mode="wait" initial={false}>
                {job?.status === "succeeded" && job.resultAssetId && !pollError ? <motion.div key={`${job.jobId}:${job.resultAssetId}`} initial={{ opacity: 0, y: 8 }} animate={{ opacity: 1, y: 0 }} exit={{ opacity: 0 }} transition={transition} className="overflow-hidden rounded-2xl border border-border bg-card">
                  <p className="break-words px-5 pt-4 text-xs text-muted-foreground">{t("resultTarget", { name: images.find(image => image.id === job.targetId)?.altText || job.targetId })}</p>
                  <GeneratedResult assetId={job.resultAssetId} projectId={projectId} applied={generation.applied} canApply={generation.targetId === job.targetId} busy={busy !== null} onApply={generation.apply} />
                </motion.div>
                  : <motion.div key={resultState} initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={transition} className="flex min-h-[22rem] flex-col items-center justify-center rounded-3xl border-2 border-dashed border-border px-5 py-10 text-center sm:min-h-[28rem]">
                    <div className="mb-5 flex aspect-square w-36 items-center justify-center rounded-2xl border border-border bg-card shadow-sm sm:w-48">
                      <motion.span animate={pending && !reduceMotion ? { scale: [1, 1.08, 1] } : { scale: 1 }} transition={pending && !reduceMotion ? { duration: 2, repeat: Infinity, ease: "easeInOut" } : { duration: 0 }} className="flex size-14 items-center justify-center rounded-2xl bg-primary/15 text-primary">
                        {pending ? <LoaderCircle className="size-7 animate-spin motion-reduce:animate-none" /> : <Sparkles className="size-7" />}
                      </motion.span>
                    </div>
                    <h3 className="max-w-sm text-base font-medium sm:text-lg" role="status">{pollError ? t("statusInterrupted") : waiting ? t(`statuses.${status}`) : busy === "generate" ? t("submitting")
                      : job?.status === "failed" || job?.status === "cancelled" ? t(`statuses.${job.status}`) : unresolved ? t("statusUnconfirmed") : generation.actionError ? t("statusFailed") : t("emptyTitle")}</h3>
                    <p className="mt-2 max-w-sm text-sm leading-6 text-muted-foreground">{pollError ? t("pollHelp") : waiting ? t("waitingHelp") : t("emptyHelp")}</p>
                    {pollError && <Button variant="outline" className="mt-5" onClick={generation.retryPolling}><RefreshCw />{t("checkStatus")}</Button>}
                    {pollError === "sessionExpired" && <Button asChild variant="ghost" className="mt-2"><Link href={`/login?next=${encodeURIComponent(`/projects/${projectId}/generate`)}`}>{t("login")}</Link></Button>}
                  </motion.div>}
              </AnimatePresence>
              <p className="mt-4 flex items-start gap-2 text-xs leading-6 text-muted-foreground"><ShieldCheck size={15} className="mt-1 shrink-0 text-primary" />{t("resultHelp")}</p>
            </motion.section>
          </div>}
      </main>
    </div>
  </MotionConfig>;
}

function GeneratedResult({ assetId, projectId, applied, canApply, busy, onApply }: {
  assetId: string; projectId: string; applied: boolean; canApply: boolean; busy: boolean; onApply: () => Promise<boolean>;
}) {
  const t = useTranslations("generation");
  const notify = useToast();
  const [preview, setPreview] = useState<{ url: string; extension: string } | null>(null);
  const [imageReady, setImageReady] = useState(false);
  const [failed, setFailed] = useState(false);
  const [retry, setRetry] = useState(0);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [previewScope, setPreviewScope] = useState({ assetId, retry });
  if (previewScope.assetId !== assetId || previewScope.retry !== retry) {
    setPreviewScope({ assetId, retry });
    setPreview(null);
    setImageReady(false);
    setFailed(false);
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
      } catch {
        if (active) setFailed(true);
      } finally { request.finish(); }
    }
    void loadImage();
    return () => { active = false; if (objectUrl) URL.revokeObjectURL(objectUrl); };
  }, [assetId, retry]);

  return <div className="space-y-5 p-5 sm:p-7">
    <div className="flex min-h-72 items-center justify-center overflow-hidden rounded-xl border border-border bg-muted p-3 sm:min-h-96">
      {failed ? <div className="p-4 text-center"><p role="alert" className="text-sm text-destructive">{t("imageLoadFailed")}</p><Button variant="outline" className="mt-4" onClick={() => setRetry(value => value + 1)}>{t("retry")}</Button></div>
        // Blob URLs are already fetched with authentication and have no known dimensions.
        // eslint-disable-next-line @next/next/no-img-element
        : preview ? <img src={preview.url} alt={t("resultAlt")} className="max-h-[34rem] max-w-full rounded-lg object-contain" onLoad={() => setImageReady(true)} onError={() => { setFailed(true); setImageReady(false); }} />
          : <span role="status" className="flex items-center gap-2 text-sm text-muted-foreground"><LoaderCircle className="size-5 animate-spin motion-reduce:animate-none" />{t("loadingImage")}</span>}
    </div>
    <div className="flex flex-wrap gap-3">
      {imageReady && preview && !failed && <Button asChild variant="outline"><a href={preview.url} download={`infocraft-${assetId}.${preview.extension}`}
        onClick={() => notify({ id: "generation-download", kind: "success", message: "generation.downloadStarted" })}><Download />{t("download")}</a></Button>}
      <Dialog.Root open={confirmOpen} onOpenChange={open => { if (!busy) setConfirmOpen(open); }}>
        <Dialog.Trigger asChild><Button disabled={busy || applied || !canApply || !imageReady || failed}>{applied ? <Check /> : <ArrowRight />}{applied ? t("applied") : t("apply")}</Button></Dialog.Trigger>
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-50 bg-black/60" />
          <Dialog.Content className="fixed left-1/2 top-1/2 z-50 w-[calc(100%_-_2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-border bg-popover p-6 text-popover-foreground shadow-xl">
            <Dialog.Title className="pr-9 text-lg font-semibold">{t("confirmTitle")}</Dialog.Title>
            <Dialog.Description className="mt-3 text-sm leading-6 text-muted-foreground">{t("confirmDescription")}</Dialog.Description>
            <div className="mt-6 flex flex-wrap justify-end gap-3">
              <Dialog.Close asChild><Button variant="outline" disabled={busy}>{t("cancel")}</Button></Dialog.Close>
              <Button disabled={busy} onClick={async () => { if (await onApply()) setConfirmOpen(false); }}>{busy && <LoaderCircle className="animate-spin motion-reduce:animate-none" />}{busy ? t("applying") : t("confirmApply")}</Button>
            </div>
            <Dialog.Close asChild><Button variant="ghost" size="icon" disabled={busy} aria-label={t("cancel")} className="absolute right-2 top-2"><X /></Button></Dialog.Close>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </div>
    {!canApply && !applied && <p className="text-sm leading-6 text-muted-foreground">{t("reselectTarget")}</p>}
    <Button asChild variant="ghost"><Link href={`/projects/${projectId}/edit`}>{t("openEditor")}<ArrowRight /></Link></Button>
  </div>;
}
