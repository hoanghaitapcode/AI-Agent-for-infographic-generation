import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import type { NavigationState } from "@/types/navigation";
import { PreviewChanges } from "./PreviewChanges";
import { OutlineEditorPanel } from "./OutlineEditorPanel";
import { usePlanning } from "./usePlanning";
import type { ResolvedBrief } from "./api";
import styles from "../generation.module.css";

type Props = {
  projectId: string;
  artifactId: string;
  locale: "vi" | "en";
  prompt: string;
  flush: () => Promise<boolean>;
  locked: boolean;
  onState: (state: NavigationState) => void;
};

export function GuidedPanel({projectId, artifactId, locale, prompt, flush, locked, onState}: Props) {
  const t = useTranslations("planning");
  const g = useTranslations("generation.guided");
  const p = usePlanning(projectId, artifactId);
  const { loaded, error, loading } = p;
  const [source, setSource] = useState<string>();
  const [sourceOnly, setSourceOnly] = useState<boolean>();
  const [submitting, setSubmitting] = useState(false);
  const input = loaded?.active?.contentInput;
  const baseline = input?.sourceId === null ? "" : loaded?.source?.text ?? "";
  const text = source ?? baseline;
  const strict = sourceOnly ?? input?.sourceOnly ?? false;
  const changed = text !== baseline || strict !== (input?.sourceOnly ?? false);
  const dirty = p.outlineDirty || changed;
  const busy = submitting || p.busy;
  const stale = Boolean(input && (input.prompt !== prompt || changed));
  const blocked = Boolean(p.pendingAttempt || p.pendingSave || p.waiting || p.directionsPending || error === "workspace_conflict");
  const length = promptLength(text);
  const canAnalyse = !locked && !busy && !blocked && loaded?.canAnalyse && !p.outlineDirty &&
    length <= 50000 && promptLength(prompt) <= PROMPT_MAX_LENGTH && Boolean(prompt.trim() || text.trim());

  useEffect(() => {
    onState({dirty, busy});
    return () => onState({dirty:false, busy:false});
  }, [dirty, busy, onState]);

  async function analyse() {
    if (!canAnalyse) return;
    if ((p.outlineDraft || loaded?.workspace.approvedOutlineId) && !window.confirm(g("replace"))) return;
    setSubmitting(true);
    try {
      if (await flush()) await p.analyse({prompt, locale, sourceOnly:strict}, text);
    } finally { setSubmitting(false); }
  }

  if (loading) return <p role="status">{t("loading")}</p>;
  if (!loaded) return <div role="alert">{t("errors.generic")} <Button variant="outline" onClick={p.reload}>{t("reload")}</Button></div>;
  const evaluation = loaded.active?.evaluation;
  const draft = p.outlineDraft;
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
      {p.outlineDirty && <p className={styles.notice}>{g("saveFirst")}</p>}
      <Button className={styles.generateButton} disabled={!canAnalyse} onClick={() => void analyse()}>
        {busy ? p.outlineWaiting ? g("outlining") : submitting ? g("analysing") : g("saving") :
          loaded.active || p.question ? t("analyzeAgain") : t("analyze")}
      </Button>
      {p.question && <p role="status" className={styles.notice}>{p.question}</p>}
    </>}
    {(error || blocked || (!busy && p.outlineInterrupted)) && <div role="alert" className={styles.error}>
      <p>{error && t.has(`errors.${error}`) ? t(`errors.${error}`) : t("errors.generic")}</p>
      <Button variant="outline" disabled={busy} onClick={p.reload}>{t("reload")}</Button>
    </div>}
    {loaded.active && !busy && <div className="grid gap-1">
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
    {loaded.enabled && !blocked && p.outlineDraft?.pagePlan &&
      (!loaded.activeOutline || p.outlineDirty ? <p className={styles.fieldHelp}>{g("previewSave")}</p> :
      <PreviewChanges key={loaded.activeOutline.id}
        count={p.outlineDraft.pages.length} preview={p.preview} apply={p.updateOutlineDraft} busy={busy} />)}
    {loaded.active && (p.outlineDraft || (resume && !busy)) && (
      <OutlineEditorPanel
        contentFirst={p.contentFirst}
        outlineDraft={p.outlineDraft}
        activeOutline={loaded.activeOutline}
        candidateOutline={p.candidateOutline}
        outlineIssues={loaded.outlineIssues}
        analysis={loaded.active}
        source={loaded.source}
        onDraftChange={p.updateOutlineDraft}
        disabled={!loaded.enabled || blocked}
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
  </div>;
}
