"use client";

import { useEffect, useState, type KeyboardEvent as ReactKeyboardEvent } from "react";
import { useTranslations } from "next-intl";
import { BookOpen, FileText, ScanText } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { NavigationState } from "@/types/navigation";
import type { Analysis, Brief, BriefContent, Source } from "./api";
import { GenerationBatchPanel } from "./batch/GenerationBatchPanel";
import { DirectionsPanel } from "./DirectionsPanel";
import { EvidenceExcerpt } from "./EvidenceExcerpt";
import { usePlanning } from "./usePlanning";
import styles from "./planning.module.css";

const goals = ["summarize", "communicate", "guide"] as const;
const details = ["standard", "concise"] as const;
const knownErrors = [
  "workspace_conflict", "unconfirmed", "unauthenticated", "planning_unavailable", "text_provider_unavailable",
  "provider_unavailable", "provider_outcome_unknown", "context_limit_exceeded", "invalid_model_output",
  "planning_limit_reached", "request_in_progress", "not_found", "pending_expired",
] as const;

function AnalysisResult({ analysis, source, brief, active }: { analysis: Analysis; source: Source; brief: Brief; active: boolean }) {
  const t = useTranslations("planning");
  const points = Array.from(source.text);
  return <div className={styles.results}>
    <header className={styles.summary}>
      <div className={styles.labels}>
        <span className={styles.tag}>{t(active ? "active" : "candidate")}</span>
        <span className={styles.tag}>{t(analysis.provider.mode === "mock" ? "mock" : "real")}</span>
      </div>
      <h3>{analysis.topic}</h3>
      <p>{analysis.mainMessage}</p>
    </header>
    <ul className={styles.units}>
      {analysis.units.map(unit => <li className={styles.unit} key={unit.id}>
        <span className={styles.tag} data-required={unit.priority === "required"}>{t(unit.priority)}</span>
        <p>{unit.text}</p>
        <details className={styles.disclosure}>
          <summary>{t("viewEvidence")}</summary>
          {unit.evidence.map((evidence, index) => <EvidenceExcerpt key={index} evidence={evidence} source={source} points={points} />)}
          {unit.facts.length > 0 && <ul className={styles.facts}>{unit.facts.map(fact => <li key={fact.id}>
            <strong>{t("keepFact")} <span>{fact.literal}</span></strong>
            <EvidenceExcerpt evidence={fact.evidence} source={source} points={points} />
          </li>)}</ul>}
        </details>
        {unit.facts.length > 0 && <p className={styles.factSummary}>
          <strong>{t("keepFact")}</strong> {unit.facts.map(fact => fact.literal).join(" · ")}
        </p>}
      </li>)}
    </ul>
    {analysis.ambiguities.length > 0 && <section className={styles.warning}>
      <h4>{t("ambiguities")}</h4>
      <ul>{analysis.ambiguities.map(item => <li key={item.id}>{item.message}</li>)}</ul>
    </section>}
    {analysis.unmetMustKeepNotes.length > 0 && <section className={styles.warning}>
      <h4>{t("unmetNotes")}</h4>
      <ul>{analysis.unmetMustKeepNotes.map(index => <li key={index}>{brief.mustKeepNotes[index] ?? t("invalidEvidence")}</li>)}</ul>
    </section>}
  </div>;
}

export function PlanningWorkspace({ projectId, artifactId, onNavigationStateChange, onArtifactsChanged }: {
  projectId: string;
  artifactId: string;
  onNavigationStateChange: (state: NavigationState) => void;
  /** Generating from an outline adds artifacts and saves images into them. */
  onArtifactsChanged?: () => void;
}) {
  const t = useTranslations("planning");
  const p = usePlanning(projectId, artifactId);
  const { loaded, drafts, candidate, job, error, loading, busy, waiting, pendingSave, pendingAttempt, pollInterrupted, sourceDirty, briefDirty } = p;
  const dirty = sourceDirty || briefDirty || p.directionDirty || p.urlDirty;
  const [batchBusy, setBatchBusy] = useState(false);
  const [sourceAttempted, setSourceAttempted] = useState(false);
  const [sourceMethod, setSourceMethod] = useState<"text" | "url">("text");
  useEffect(() => {
    onNavigationStateChange({ dirty, busy: busy || batchBusy });
    return () => onNavigationStateChange({ dirty: false, busy: false });
  }, [batchBusy, busy, dirty, onNavigationStateChange]);

  const points = Array.from(drafts.source.text).length;
  const titlePoints = Array.from(drafts.source.title).length;
  // Field errors update per field; the server re-validates every limit anyway.
  const textError = points > 50_000 ? "sourceTooLong"
    : drafts.source.text.trim().length === 0 && (sourceAttempted || drafts.source.text.length > 0) ? "sourceRequired"
      : null;
  const titleError = titlePoints > 200 ? "titleLimit" : null;
  const validSource = drafts.source.text.trim().length > 0 && points <= 50_000 && titlePoints <= 200;
  const notes = drafts.brief.notes.split(/\r?\n/).map(note => note.trim()).filter(Boolean);
  const audience = drafts.brief.audience.trim();
  const validBrief = audience.length > 0 && Array.from(audience).length <= 300 &&
    notes.length <= 10 && notes.every(note => Array.from(note).length <= 300);
  const formDisabled = busy || Boolean(pendingSave) || p.directionsPending || !loaded?.enabled;
  const result = candidate?.analysis ?? loaded?.active;
  const canAnalyze = loaded?.enabled && loaded.source && loaded.brief && !dirty && !busy && !pendingSave && !p.directionsPending && !waiting && !pollInterrupted && !pendingAttempt;
  // The workspace cleared the analysis with the last source change (or never
  // ran one): tell the user an analysis run is still needed.
  const analysisNeeded = Boolean(loaded?.source && loaded?.brief && !loaded.workspace.analysisId &&
    !job && !waiting && !candidate && !pendingAttempt);
  const failure = error ?? job?.error?.code;
  const code = knownErrors.find(item => item === failure);
  // S4-01b URL panel derivations.
  const urlValid = p.validImportDraft(p.urlDraft.trim());
  const urlJobActive = p.urlJob?.status === "queued" || p.urlJob?.status === "running";
  const urlErrorCodes = ["url_blocked", "unsupported_content", "article_not_extractable", "source_too_large",
    "upstream_timeout", "upstream_unavailable", "unconfirmed", "invalid_url", "pending_expired",
    "unauthenticated"] as const;
  const urlErrorCode = urlErrorCodes.find(item => item === p.urlError) ?? (p.urlError ? "generic" : null);
  const urlRetryable = p.urlJob?.status === "failed" && p.urlJob.error?.retryable === true;
  const urlEdited = Boolean(p.urlPreview && p.urlPreviewDraft &&
    (p.urlPreviewDraft.title !== p.urlPreview.title || p.urlPreviewDraft.text !== p.urlPreview.text));
  const urlStatus = p.urlWaiting ? t(p.urlJob?.status === "running" ? "urlFetching" : "urlQueued")
    : p.urlError ? ""
      : urlJobActive || (p.urlAttempt && !p.urlJob) ? t("urlStopped") : "";
  const urlCanResume = !p.urlWaiting && !p.urlError && (urlJobActive || Boolean(p.urlAttempt && !p.urlJob));

  function selectSourceMethod(next: "text" | "url") {
    setSourceMethod(next);
  }

  function sourceTabKeys(event: ReactKeyboardEvent<HTMLDivElement>) {
    const order: ("text" | "url")[] = ["text", "url"];
    const index = order.indexOf(sourceMethod);
    let next = -1;
    if (event.key === "ArrowRight") next = (index + 1) % order.length;
    else if (event.key === "ArrowLeft") next = (index - 1 + order.length) % order.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = order.length - 1;
    if (next >= 0) {
      event.preventDefault();
      setSourceMethod(order[next]);
      document.getElementById(`planning-source-${order[next]}-tab`)?.focus();
    }
  }

  function changeBrief(values: Partial<typeof drafts.brief>) {
    p.updateDrafts({ ...drafts, brief: { ...drafts.brief, ...values } });
  }

  function submitBrief() {
    const { goal, detail, desiredPageCount } = drafts.brief;
    const content: BriefContent = { goal, audience, detail, contentLanguage: "vi", desiredPageCount, mustKeepNotes: notes };
    void p.save("brief", content);
  }

  function changeUrlPreview(values: Partial<NonNullable<typeof p.urlPreviewDraft>>) {
    if (p.urlPreviewDraft) p.setUrlPreviewDraft({ ...p.urlPreviewDraft, ...values });
  }

  return <div className={styles.page}>
    <header className={styles.header}>
      <p className={styles.eyebrow}><ScanText size={16} aria-hidden="true" />{t("eyebrow")}</p>
      <h2>{t("title")}</h2>
      <p>{t("intro")}</p>
    </header>
    {loading ? <p role="status" className={styles.card}>{t("loading")}</p> : <>
      {failure && <div className={styles.alert} role="alert">
        <p>{t(code ? `errors.${code}` : "errors.generic")}</p>
        {failure === "workspace_conflict" && p.conflict && <p className={styles.hint}>
          {t("conflictServer", {
            version: p.conflict.workspace.version,
            title: p.conflict.source?.title || p.conflict.source?.text.slice(0, 60) || t("source"),
          })}
        </p>}
        {(failure === "workspace_conflict" || failure === "pending_expired" || !loaded) && <Button type="button" variant="outline" size="sm" onClick={p.reload}>{t("reload")}</Button>}
        {failure === "workspace_conflict" && pendingSave?.request && <Button type="button" variant="outline" size="sm"
          disabled={busy} onClick={() => void p.adoptLocalVersion()}>{t("conflictKeepLocal")}</Button>}
      </div>}
      {p.sourceRecovery && loaded && <div className={styles.alert} role="status">
        <p>{t("draftNotice")}</p>
        <Button type="button" variant="outline" size="sm" onClick={p.keepLocalDraft}>{t("draftKeep")}</Button>
        <Button type="button" variant="ghost" size="sm" onClick={p.useServerSource}>{t("draftUseServer")}</Button>
      </div>}
      {loaded && <>
        {!loaded.enabled && <div className={styles.card} role="status">
          <p>{t("disabled")}</p>
          <p className={styles.hint}>{t("disabledHint")}</p>
        </div>}
        {pendingSave && !busy && error !== "workspace_conflict" && <div className={styles.alert}>
          <p>{t("pendingSave")}</p>
          <Button variant="outline" size="sm" onClick={() => void p.retrySave()}
            disabled={!pendingSave.request && !candidate && !pendingSave.bind?.directionSetId}>{t("retrySave")}</Button>
          <Button variant="ghost" size="sm" onClick={p.reload}>{t("reload")}</Button>
        </div>}
        {(loaded.enabled || loaded.source || loaded.brief) && <div className={styles.inputs}>
          <section className={styles.card} aria-labelledby="planning-source">
            <div className={styles.cardHeading}><FileText size={18} aria-hidden="true" /><h3 id="planning-source">{t("source")}</h3></div>
            <div className={styles.tablist} role="tablist" aria-label={t("source")} onKeyDown={sourceTabKeys}>
              <button type="button" role="tab" id="planning-source-text-tab" className={styles.tab}
                aria-selected={sourceMethod === "text"} aria-controls="planning-source-text-panel"
                tabIndex={sourceMethod === "text" ? 0 : -1} onClick={() => selectSourceMethod("text")}>
                {t("sourceMethodText")}
              </button>
              <button type="button" role="tab" id="planning-source-url-tab" className={styles.tab}
                aria-selected={sourceMethod === "url"} aria-controls="planning-source-url-panel"
                tabIndex={sourceMethod === "url" ? 0 : -1} onClick={() => selectSourceMethod("url")}>
                {t("sourceMethodUrl")}
              </button>
            </div>
            {sourceMethod === "text" ? <form id="planning-source-text-panel" role="tabpanel"
              aria-labelledby="planning-source-text-tab" className={styles.stack} onSubmit={event => {
                event.preventDefault();
                setSourceAttempted(true);
                if (validSource && !formDisabled) void p.save("source");
              }}>
              <label htmlFor="planning-source-title">{t("sourceTitle")}
                <input id="planning-source-title" value={drafts.source.title} disabled={formDisabled}
                  aria-invalid={titleError ? true : undefined}
                  aria-describedby={titleError ? "planning-source-title-error" : undefined}
                  onChange={event => p.updateDrafts({ ...drafts, source: { ...drafts.source, title: event.target.value } })} />
              </label>
              {titleError && <p id="planning-source-title-error" role="alert" className={styles.fieldError}>{t(titleError)}</p>}
              <label htmlFor="planning-source-text">{t("sourceText")}
                <textarea id="planning-source-text" rows={7} value={drafts.source.text} disabled={formDisabled}
                  aria-invalid={textError ? true : undefined}
                  aria-describedby={[textError ? "planning-source-text-error" : "", "planning-source-limit"].filter(Boolean).join(" ")}
                  onChange={event => p.updateDrafts({ ...drafts, source: { ...drafts.source, text: event.target.value } })} />
              </label>
              <p id="planning-source-limit" className={styles.hint}>{t("sourceLimit", { count: points })}</p>
              {textError && <p id="planning-source-text-error" role="alert" className={styles.fieldError}>{t(textError)}</p>}
              {analysisNeeded && <p role="status" className={styles.hint}>{t("sourceChanged")}</p>}
              <div className={styles.actions}>
                <Button type="submit" variant="outline" disabled={formDisabled || !validSource || !sourceDirty}>{t("saveSource")}</Button>
                <span className={styles.hint} role="status">
                  {busy && p.savingKind === "source" ? t("saving") : sourceDirty ? t("unsaved") : loaded.source ? t("saved") : ""}
                </span>
              </div>
            </form> : <div id="planning-source-url-panel" role="tabpanel"
              aria-labelledby="planning-source-url-tab" className={styles.stack}>
              <label htmlFor="planning-source-url">{t("urlLabel")}
                <input id="planning-source-url" value={p.urlDraft} disabled={formDisabled} autoComplete="off"
                  aria-invalid={Boolean(p.urlDraft) && !urlValid ? true : undefined}
                  aria-describedby={["planning-source-url-hint", p.urlDraft && !urlValid ? "planning-source-url-error" : ""]
                    .filter(Boolean).join(" ")}
                  onChange={event => p.setUrlDraft(event.target.value)}
                  onKeyDown={event => {
                    if (event.key === "Enter") {
                      event.preventDefault();
                      if (urlValid && !formDisabled) void p.startUrlImport();
                    }
                  }} />
              </label>
              <p id="planning-source-url-hint" className={styles.hint}>{t("urlHint")}</p>
              {p.urlDraft && !urlValid && <p id="planning-source-url-error" role="alert" className={styles.fieldError}>
                {t("urlErrors.invalid_url")}
              </p>}
              <div className={styles.actions}>
                <Button type="button" onClick={() => void p.startUrlImport()} disabled={formDisabled || !urlValid}>
                  {t("fetchUrl")}
                </Button>
                <span className={styles.hint} role="status">{urlStatus}</span>
                {p.urlWaiting && <Button type="button" variant="ghost" size="sm" onClick={p.stopUrlWaiting}>
                  {t("urlStopWaiting")}
                </Button>}
                {urlCanResume && <Button type="button" variant="outline" size="sm" onClick={() => void p.checkUrlStatus()}>
                  {t("urlResume")}
                </Button>}
              </div>
              {p.urlError && <div className={styles.alert} role="alert">
                <p>{t(`urlErrors.${urlErrorCode ?? "generic"}`)}</p>
                <p className={styles.hint}>{t(urlRetryable ? "urlErrorRetry" : "urlErrorPaste")}</p>
                <Button type="button" variant="outline" size="sm" disabled={busy} onClick={p.retryUrlImport}>
                  {t("urlRetry")}
                </Button>
                <Button type="button" variant="ghost" size="sm" onClick={() => selectSourceMethod("text")}>
                  {t("urlSwitchPaste")}
                </Button>
              </div>}
              {p.urlPreview && p.urlPreviewDraft && <div className={styles.stack}>
                <label htmlFor="planning-url-preview-title">{t("urlPreviewTitle")}
                  <input id="planning-url-preview-title" value={p.urlPreviewDraft.title} disabled={formDisabled}
                    onChange={event => changeUrlPreview({ title: event.target.value })} />
                </label>
                <label htmlFor="planning-url-preview-text">{t("urlPreviewText")}
                  <textarea id="planning-url-preview-text" rows={10} value={p.urlPreviewDraft.text} disabled={formDisabled}
                    onChange={event => changeUrlPreview({ text: event.target.value })} />
                </label>
                {p.urlPreview.provenance && (p.urlPreview.provenance as { titleTruncated?: boolean }).titleTruncated &&
                  <p role="status" className={styles.hint}>{t("urlTruncated")}</p>}
                <p className={styles.hint}>{t("urlPreviewHint")}</p>
                <div className={styles.actions}>
                  <Button type="button" disabled={formDisabled || (p.urlBound && !urlEdited)}
                    onClick={() => void p.confirmUrlSource()}>{t("saveSource")}</Button>
                  <span className={styles.hint} role="status">{p.urlBound ? t("urlBound") : t("urlUnconfirmed")}</span>
                </div>
              </div>}
            </div>}
          </section>
          <form className={styles.card} aria-labelledby="planning-brief" onSubmit={event => { event.preventDefault(); if (validBrief && !formDisabled) submitBrief(); }}>
            <div className={styles.cardHeading}><BookOpen size={18} aria-hidden="true" /><h3 id="planning-brief">{t("brief")}</h3></div>
            <div className={styles.fields}>
              <label>{t("goal")}<select value={drafts.brief.goal} disabled={formDisabled}
                onChange={event => changeBrief({ goal: event.target.value as BriefContent["goal"] })}>
                {goals.map(goal => <option key={goal} value={goal}>{t(goal)}</option>)}
              </select></label>
              <label>{t("detail")}<select value={drafts.brief.detail} disabled={formDisabled}
                onChange={event => changeBrief({ detail: event.target.value as BriefContent["detail"] })}>
                {details.map(detail => <option key={detail} value={detail}>{t(detail)}</option>)}
              </select></label>
            </div>
            <label>{t("audience")}<input value={drafts.brief.audience} disabled={formDisabled}
              onChange={event => changeBrief({ audience: event.target.value })} /></label>
            <div className={styles.fields}>
              <label>{t("pages")}<select value={drafts.brief.desiredPageCount} disabled={formDisabled}
                onChange={event => changeBrief({ desiredPageCount: event.target.value === "auto" ? "auto" : Number(event.target.value) as 1 | 2 | 3 | 4 | 5 })}>
                <option value="auto">{t("auto")}</option>
                {[1, 2, 3, 4, 5].map(count => <option key={count} value={count}>{count}</option>)}
              </select></label>
              <p className={styles.language}>{t("contentLanguage")}</p>
            </div>
            <label>{t("notes")}<textarea rows={3} value={drafts.brief.notes} disabled={formDisabled} aria-describedby="planning-notes-limit"
              onChange={event => changeBrief({ notes: event.target.value })} /></label>
            <p id="planning-notes-limit" className={styles.hint}>{t("notesHelp")}</p>
            {!validBrief && <p role="alert" className={styles.hint}>{t("briefLimit")}</p>}
            <div className={styles.actions}>
              <Button type="submit" variant="outline" disabled={formDisabled || !validBrief || Boolean(loaded.brief && !briefDirty)}>{t("saveBrief")}</Button>
              {loaded.brief && <span className={styles.hint}>{t(briefDirty ? "unsaved" : "saved")}</span>}
            </div>
          </form>
        </div>}
        <section className={styles.card} aria-labelledby="planning-result">
          <div className={styles.resultBar}>
            <h3 id="planning-result">{t("result")}</h3>
            {loaded.enabled && <Button disabled={!canAnalyze} onClick={() => void p.start()}>{t(job ? "analyzeAgain" : "analyze")}</Button>}
          </div>
          {loaded.enabled && <p className={styles.hint}>{t("providerNotice")}</p>}
          <p role="status" aria-live="polite" className={styles.hint}>
            {waiting ? t(job?.status === "running" ? "running" : "queued")
              : pollInterrupted ? t("pollInterrupted")
                : candidate ? t("ready")
                  : job?.status === "cancelled" ? t("cancelled")
                    : !result && !failure ? t("empty") : ""}
          </p>
          {job?.error && <div role="alert" className={styles.alert}>
            <p>{t(code ? `errors.${code}` : "errors.generic")}</p>
            {job.error.details?.issues && <ul className={styles.hint}>
              {job.error.details.issues.map(issue => <li key={issue}>{issue}</li>)}
            </ul>}
          </div>}
          {(pollInterrupted || pendingAttempt) && <div className={styles.actions}>
            <Button variant="outline" disabled={busy} onClick={p.checkStatus}>{t("checkStatus")}</Button>
            {pendingAttempt && loaded.enabled && <Button variant="outline" disabled={busy} onClick={() => void p.start()}>{t("retryRequest")}</Button>}
          </div>}
          {result && loaded.source && loaded.brief && result.sourceId === loaded.source.id && result.briefId === loaded.brief.id &&
            <AnalysisResult key={result.id} analysis={result} source={loaded.source} brief={loaded.brief} active={result.id === loaded.active?.id} />}
          {candidate && <Button className={styles.useButton} disabled={busy || dirty || Boolean(pendingSave) || error === "workspace_conflict"}
            onClick={() => void p.bindAnalysis()}>{t("useResult")}</Button>}
        </section>
        {!candidate && loaded.active && loaded.source && <DirectionsPanel key={loaded.active.id}
          analysis={loaded.active} source={loaded.source} directionSet={loaded.directions}
          selectedId={p.selectedDirectionId} savedId={loaded.workspace.directionId}
          savedDirection={loaded.savedDirection}
          disabled={!loaded.enabled || sourceDirty || briefDirty || Boolean(pendingSave) || Boolean(pendingAttempt) ||
            waiting || pollInterrupted || error === "workspace_conflict" || error === "pending_expired"}
          pending={p.directionsPending} busy={busy}
          hasOutline={Boolean(loaded.workspace.outlineId || loaded.workspace.approvedOutlineId)}
          saved={Boolean(loaded.directions && loaded.workspace.directionSetId === loaded.directions.id &&
            loaded.workspace.directionId === p.selectedDirectionId)}
          onRequest={() => void p.requestDirections()} onSelect={p.selectDirection} onSave={p.saveDirection} />}
        {loaded.batch && <GenerationBatchPanel key={`${loaded.userId}:${loaded.workspace.approvedOutlineId ?? ""}`}
          projectId={projectId} artifactId={artifactId} userId={loaded.userId} capability={loaded.batch}
          approvedOutlineId={loaded.workspace.approvedOutlineId} workspaceVersion={loaded.workspace.version}
          disabled={dirty || busy || Boolean(pendingSave) || Boolean(candidate) || error === "workspace_conflict"}
          onArtifactsChanged={onArtifactsChanged} onBusyChange={setBatchBusy} />}
      </>}
    </>}
  </div>;
}
