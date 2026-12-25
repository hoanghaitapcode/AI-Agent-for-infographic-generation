import { sectionItems } from "./reviewCoverage";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import type { NavigationState } from "@/types/navigation";
import { PreviewChanges } from "./PreviewChanges";
import { GenerationBatchPanel } from "./batch/GenerationBatchPanel";
import type { ImageDraft } from "../layoutPrompt";
import { GuidedDesigns } from "./GuidedDesigns";
import { OutlineEditorPanel } from "./OutlineEditorPanel";
import { usePlanning } from "./usePlanning";
import type { ResolvedBrief } from "./api";
import styles from "../generation.module.css";

type Props = {
  accountScope?: string | null;
  projectId: string;
  artifactId: string;
  locale: "vi" | "en";
  prompt: string;
  flush: () => Promise<boolean>;
  locked: boolean;
  onState: (state: NavigationState) => void;
};

export function GuidedPanel({accountScope, projectId, artifactId, locale, prompt, flush, locked, onState}: Props) {
  const t = useTranslations("planning");
  const g = useTranslations("generation.guided");
  const p = usePlanning(projectId, artifactId);
  const { loaded, error, loading } = p;
  const [source, setSource] = useState<string>();
  const [sourceOnly, setSourceOnly] = useState<boolean>();
  const [submitting, setSubmitting] = useState(false);
  const [selection, setSelection] = useState<{snapshot: string; draft: ImageDraft}>();
  const input = loaded?.active?.contentInput;
  const baseline = input?.sourceId === null ? "" : loaded?.source?.text ?? "";
  const text = source ?? baseline;
  const strict = sourceOnly ?? input?.sourceOnly ?? false;
  const changed = text !== baseline || strict !== (input?.sourceOnly ?? false);
  const dirty = Boolean(p.outlineDirty || changed || p.candidateOutline || p.proposal);
  const busy = submitting || p.busy;
  const stale = Boolean(input && (input.prompt !== prompt || changed));
  const blocked = Boolean(p.pendingAttempt || p.pendingSave || p.waiting || p.directionsPending || error === "workspace_conflict");
  const revision = useRef(0);
  const { discardProposal } = p;
  useLayoutEffect(() => {
    const current = ++revision.current;
    return () => { revision.current = current + 1; };
  }, [prompt, locale, text, strict]);
  useEffect(() => {
    if (p.proposal && !p.proposal.isCurrent()) discardProposal();
  }, [p.proposal, prompt, locale, text, strict, discardProposal]);
  const length = promptLength(text);
  const canAnalyse = !locked && !busy && !blocked && loaded?.canAnalyse && !p.proposal &&
    length <= 50000 && promptLength(prompt) <= PROMPT_MAX_LENGTH && Boolean(prompt.trim() || text.trim());

  useEffect(() => {
    onState({dirty, busy});
    return () => onState({dirty:false, busy:false});
  }, [dirty, busy, onState]);

  async function analyse() {
    if (!canAnalyse) return;

    const base = revision.current;
    const isCurrent = () => base === revision.current;
    setSubmitting(true);
    try {
      if (await flush() && isCurrent()) await p.analyse({prompt, locale, sourceOnly:strict}, text, isCurrent);
    } finally { setSubmitting(false); }
  }

  function reload() {
    if (dirty && !window.confirm(g("discardReload"))) return;
    setSource(undefined);
    setSourceOnly(undefined);
    p.discardAndReload();
  }

  if (loading) return <p role="status">{t("loading")}</p>;
  if (!loaded) return <div role="alert">{t("errors.generic")} <Button variant="outline" onClick={p.reload}>{t("reload")}</Button></div>;
  const evaluation = loaded.active?.evaluation;
  const draft = p.outlineDraft;
  const approved = loaded.activeOutline;
  const snapshot = JSON.stringify([approved?.id, approved?.contentHash, loaded.workspace.version, locale]);
  const design = selection?.snapshot === snapshot ? selection.draft : {prompt:""};
  const ready = loaded.enabled && p.contentFirst && !dirty && !blocked && !stale && approved?.status === "approved" &&
    approved.id === loaded.workspace.approvedOutlineId && approved.contentHash;
  const brief = draft?.brief ?? evaluation?.brief;
  function updateBrief(patch: Partial<ResolvedBrief>) {
    if (draft && brief) p.updateOutlineDraft({...draft, brief:{...brief,...patch}, ...(patch.mustKeepNotes && {acknowledgments:[]})});
  }
  const resume = loaded.canAnalyse && !stale && !p.outlineDraft && p.contentFirst && input;
  return <div className="grid min-w-0 gap-4">
    {!loaded.enabled ? <p role="status">{t("disabled")}</p> : <>
      <label className={styles.inputLabel} htmlFor="studio-source">{g("source")}</label>
      <div className={styles.promptBox}>
        <textarea id="studio-source" value={text} rows={5} onChange={e => setSource(e.target.value)}
          disabled={busy} aria-invalid={length > 50000} aria-describedby="source-limit" />
        <p className="px-3 pb-2 text-right text-xs" id="source-limit">{length.toLocaleString(locale)} / {Number(50000).toLocaleString(locale)}</p>
      </div>
      {length > 50000 && <p role="alert" className={styles.error}>{g("sourceLimit")}</p>}
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={strict} disabled={busy} onChange={e => setSourceOnly(e.target.checked)} />
        {g("strict")}
      </label>
      {loaded.canAnalyse ? <p className={styles.fieldHelp}>{t("providerNotice")}</p> :
        <p role="status">{t("errors.text_provider_unavailable")}</p>}
      {stale && <p role="status" className={styles.notice}>{g("stale")}</p>}
      {dirty && <p className={styles.notice}>{g("dirty")}</p>}
      <Button className={styles.generateButton} disabled={!canAnalyse} onClick={() => void analyse()}>
        {busy ? p.outlineWaiting ? g("outlining") : submitting ? g("analysing") : g("saving") :
          loaded.active || p.question ? t("analyzeAgain") : t("analyze")}
      </Button>
      {p.question && <p role="status" className={styles.notice}>{p.question}</p>}
    </>}
    {(error || blocked || (!busy && p.outlineInterrupted)) && <div role="alert" className={styles.error}>
      <p>{error === "workspace_conflict" ? g("conflict") :
        error && t.has(`errors.${error}`) ? t(`errors.${error}`) : t("errors.generic")}</p>
      <Button variant="outline" disabled={busy} onClick={reload}>{t("reload")}</Button>
    </div>}
    {loaded.active && <div className="grid min-w-0 gap-1 [overflow-wrap:anywhere]">
      {!evaluation?.brief && <><h3 className="font-semibold">{loaded.active.topic}</h3><p>{loaded.active.mainMessage}</p></>}
      {loaded.active.provider && <span className="text-xs">{t(loaded.active.provider.mode)}</span>}
      {evaluation && <>
        <strong>{g(evaluation.decision)}</strong>
        <p className={styles.fieldHelp}>{evaluation.reason}</p>
        {!!evaluation.missingAspects?.length && <p>{g("missing")} · {evaluation.missingAspects.join(", ")}</p>}
        {brief && <fieldset disabled={!draft?.pagePlan || blocked || !loaded.enabled || busy}
          className="grid min-w-0 gap-3 text-sm sm:grid-cols-2">
          {(["topic", "mainMessage", "audience", "goal", "contentLanguage"] as const).map(key => {
            const original = key === "topic" || key === "mainMessage" ? loaded.active?.[key] : evaluation.brief[key];
            const value = brief[key] ?? original ?? "";
            const props = {"aria-label":g(key),value,className:"min-w-0 rounded-md border bg-background p-2"};
            return <label key={key} className="grid min-w-0 gap-1">
              <span>{g(key)} · {g(value === original ? evaluation.origins[key] : "edited")}</span>
              {key === "goal" ? <select {...props} onChange={e => updateBrief({goal:e.target.value as ResolvedBrief["goal"]})}>
                {(["summarize","communicate","guide"] as const).map(goal => <option key={goal} value={goal}>{t(goal)}</option>)}
              </select> : key === "contentLanguage" ? <select {...props} onChange={e => updateBrief({contentLanguage:e.target.value as "vi"|"en"})}>
                <option value="vi">Tiếng Việt</option><option value="en">English</option>
              </select> : <input {...props} onChange={e => updateBrief({[key]:e.target.value})}/>}
            </label>;
          })}
          <label className="grid min-w-0 gap-1">{g("notes")}
            <textarea className="rounded-md border p-2" value={(brief.mustKeepNotes ?? []).join("\n")}
              onChange={e => updateBrief({mustKeepNotes:e.target.value ? e.target.value.split("\n") : []})}/>
          </label>
        </fieldset>}
      </>}
    </div>}
    {p.proposal && <section className="grid gap-2 rounded-lg border p-3 text-sm [overflow-wrap:anywhere]">
      <strong>{g("proposal")} · {p.proposal.analysis.topic}</strong>
      <p>{p.proposal.analysis.mainMessage}</p>
      {p.proposal.outline.brief && <p>{p.proposal.outline.brief.audience} · {t(p.proposal.outline.brief.goal)} · {p.proposal.outline.brief.contentLanguage}</p>}
      {p.proposal.outline.pages.map((page,i) => <div key={page.id}>
        <strong>{i+1}. {page.title}</strong>
        {page.sections.map(section => <div key={section.id}>
          <p>{section.heading}</p>
          {sectionItems(section).map(item => <p key={item.id}>{item.text}</p>)}
        </div>)}
      </div>)}
      <Button disabled={busy || blocked} onClick={() => void p.proposal?.accept()}>{g("accept")}</Button>
      <Button variant="outline" disabled={busy} onClick={p.discardProposal}>{g("discard")}</Button>
    </section>}
    {loaded.enabled && !blocked && !p.proposal && p.outlineDraft?.pagePlan &&
      (!loaded.activeOutline || p.outlineDirty ? <p className={styles.fieldHelp}>{g("previewSave")}</p> :
      <PreviewChanges key={loaded.activeOutline.id} current={p.outlineDraft}
        count={p.outlineDraft.pages.length} preview={p.preview} apply={p.updateOutlineDraft} busy={busy} />)}
    {loaded.active && (p.outlineDraft || (resume && !busy)) && (
      <OutlineEditorPanel
        contentFirst={p.contentFirst}
        approvalStale={stale || blocked || !!p.proposal}
        outlineDraft={p.outlineDraft}
        activeOutline={loaded.activeOutline}
        candidateOutline={p.candidateOutline}
        outlineIssues={loaded.outlineIssues}
        analysis={loaded.active}
        source={loaded.source}
        onDraftChange={p.updateOutlineDraft}
        disabled={!loaded.enabled || blocked || !!p.proposal}
        busy={busy}
        outlineWaiting={p.outlineWaiting}
        outlineInterrupted={p.outlineInterrupted}
        outlineDirty={p.outlineDirty}
        onGenerateOutline={() => void p.startOutlineJob()}
        onSaveDraft={p.saveOutlineDraft}
        onApprove={p.approveOutline}
        onUpdateTitle={p.updatePageTitle}
        onAddPage={p.addPage}
        onRemovePage={p.removePage}
        onMovePage={p.movePage}
        onAddSection={p.addSection}
        onRemoveSection={p.removeSection}
        onMoveSection={p.moveSection}
        onUpdateSection={p.updateSection}
      />
    )}
    {ready && approved &&
      <GuidedDesigns key={snapshot} accountScope={accountScope} draft={design} select={draft => setSelection({snapshot, draft})}
        guidedStyles={loaded.batch?.guidedEnabled ? loaded.batch.styles ?? null : undefined}
        outline={approved} version={loaded.workspace.version} locale={locale} disabled={locked || busy} />}
    {loaded.batch && <GenerationBatchPanel key={loaded.workspace.approvedOutlineId}
      projectId={projectId} artifactId={artifactId} userId={loaded.userId} capability={loaded.batch}
      approvedOutlineId={loaded.workspace.approvedOutlineId} workspaceVersion={loaded.workspace.version}
      reviewedHash={approved?.contentHash}
      guided={ready && design.layoutId ? {layoutId:design.layoutId, variantId:design.variantId, styleId:design.styleId} : null}
      disabled={locked || busy || !ready} />}
  </div>;
}
