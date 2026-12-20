"use client";

import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import type { NavigationState } from "@/types/navigation";
import type { Analysis, Brief, BriefContent, Source } from "./api";
import { GenerationBatchPanel } from "./batch/GenerationBatchPanel";
import { DirectionsPanel } from "./DirectionsPanel";
import { OutlineEditorPanel } from "./OutlineEditorPanel";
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
    {analysis.ambiguities.length > 0 && <section className={styles.warning}>
      <h4>{t("ambiguities")}</h4>
      <ul>{analysis.ambiguities.map(item => <li key={item.id}>{item.message}</li>)}</ul>
    </section>}
    {analysis.unmetMustKeepNotes.length > 0 && <section className={styles.warning}>
      <h4>{t("unmetNotes")}</h4>
      <ul>{analysis.unmetMustKeepNotes.map(index => <li key={index}>{brief.mustKeepNotes[index] ?? t("invalidEvidence")}</li>)}</ul>
    </section>}
    <ul className={styles.units}>
      {analysis.units.map(unit => <li className={styles.unit} key={unit.id}>
        <span className={styles.tag} data-required={unit.priority === "required"}>{t(unit.priority)}</span>
        <p>{unit.text}</p>
        {unit.facts.length > 0 && <p className={styles.factSummary}>
          <strong>{t("keepFact")}</strong> {unit.facts.map(fact => fact.literal).join(" · ")}
        </p>}
        <details className={styles.disclosure}>
          <summary>{t("viewEvidence")}</summary>
          {unit.evidence.map((evidence, index) => <EvidenceExcerpt key={index} evidence={evidence} source={source} points={points} />)}
          {unit.facts.length > 0 && <ul className={styles.facts}>{unit.facts.map(fact => <li key={fact.id}>
            <strong>{t("keepFact")} <span>{fact.literal}</span></strong>
            <EvidenceExcerpt evidence={fact.evidence} source={source} points={points} />
          </li>)}</ul>}
        </details>
      </li>)}
    </ul>
  </div>;
}

export function PlanningWorkspace({ projectId, artifactId, onNavigationStateChange, onArtifactsChanged, onAvailabilityChange }: {
  projectId: string;
  artifactId: string;
  onNavigationStateChange: (state: NavigationState) => void;
  /** Generating from an outline adds artifacts and saves images into them. */
  onArtifactsChanged?: () => void;
  onAvailabilityChange?: (available: boolean) => void;
}) {
  const t = useTranslations("planning");
  const direction = useTranslations("directions");
  const outline = useTranslations("outline");
  const p = usePlanning(projectId, artifactId);
  const { loaded, drafts, candidate, job, error, loading, busy, waiting, pendingSave, pendingAttempt, pollInterrupted, sourceDirty, briefDirty } = p;
  const dirty = sourceDirty || briefDirty || p.directionDirty || p.outlineDirty;
  const available = loaded ? loaded.enabled || loaded.workspace.version > 0 : undefined;
  useEffect(() => {
    if (available !== undefined) onAvailabilityChange?.(available);
  }, [available, onAvailabilityChange]);
  const [batchBusy, setBatchBusy] = useState(false);
  useEffect(() => {
    onNavigationStateChange({ dirty, busy: busy || batchBusy });
    return () => onNavigationStateChange({ dirty: false, busy: false });
  }, [batchBusy, busy, dirty, onNavigationStateChange]);

  const points = Array.from(drafts.source.text).length;
  const titlePoints = Array.from(drafts.source.title).length;
  const validSource = drafts.source.text.trim().length > 0 && points <= 50_000 && titlePoints <= 200;
  const notes = drafts.brief.notes.split(/\r?\n/).map(note => note.trim()).filter(Boolean);
  const audience = drafts.brief.audience.trim();
  const validBrief = audience.length > 0 && Array.from(audience).length <= 300 &&
    notes.length <= 10 && notes.every(note => Array.from(note).length <= 300);
  const formDisabled = busy || p.outlineDirty || Boolean(pendingSave) || p.directionsPending || !loaded?.enabled || error === "workspace_conflict";
  const result = candidate?.analysis ?? loaded?.active;
  const hasOutlineStep = !candidate && p.hasOutlineInputs && Boolean(loaded?.enabled || loaded?.activeOutline);
  const canAnalyze = !formDisabled && loaded?.source && loaded.brief && !dirty && !waiting && !pollInterrupted && !pendingAttempt;
  const failure = error ?? job?.error?.code;
  const code = knownErrors.find(item => item === failure);

  function changeBrief(values: Partial<typeof drafts.brief>) {
    p.updateDrafts({ ...drafts, brief: { ...drafts.brief, ...values } });
  }

  function submitBrief() {
    const { goal, detail, desiredPageCount } = drafts.brief;
    const content: BriefContent = { goal, audience, detail, contentLanguage: "vi", desiredPageCount, mustKeepNotes: notes };
    void p.save("brief", content);
  }

  return <div className={styles.page}>
    <header className={styles.header}>
      <h2>{t("title")}</h2>
      <p>{t("intro")}</p>
      {result && <nav className={styles.stageNav} aria-label={t("title")}>
        <a href="#planning-source">{t("source")}</a>
        <a href="#planning-result">{t("result")}</a>
        {!candidate && loaded?.active && loaded.source && <a href="#direction-heading">{direction("title")}</a>}
        {hasOutlineStep && <a href="#outline-heading">{outline("title")}</a>}
      </nav>}
    </header>
    {loading ? <p role="status" className={styles.card}>{t("loading")}</p> : <>
      {failure && <div className={styles.alert} role="alert">
        <p>{t(code ? `errors.${code}` : "errors.generic")}</p>
        {(failure === "workspace_conflict" || failure === "pending_expired" || !loaded) && <Button type="button" variant="outline" size="sm" onClick={p.reload}>{t("reload")}</Button>}
      </div>}
      {loaded && <>
        {!loaded.enabled && <p className={styles.card} role="status">{t("disabled")}</p>}
        {p.outlineDirty && <p className={styles.hint}>{outline("saveBeforeChangingInputs")}</p>}
        {pendingSave && !busy && error !== "workspace_conflict" && <div className={styles.alert}>
          <p>{t("pendingSave")}</p>
          <Button variant="outline" size="sm" onClick={() => void p.retrySave()}
            disabled={!pendingSave.request && !candidate && !pendingSave.bind?.directionSetId}>{t("retrySave")}</Button>
          <Button variant="ghost" size="sm" onClick={p.reload}>{t("reload")}</Button>
        </div>}
        {(loaded.enabled || loaded.source || loaded.brief) && <div className={styles.inputs}>
          <form className={styles.card} aria-labelledby="planning-source" onSubmit={event => { event.preventDefault(); if (validSource && !formDisabled) void p.save("source"); }}>
            <h3 className={styles.cardHeading} id="planning-source" tabIndex={-1}>{t("source")}</h3>
            <label>{t("sourceTitle")}<input value={drafts.source.title} disabled={formDisabled}
              onChange={event => p.updateDrafts({ ...drafts, source: { ...drafts.source, title: event.target.value } })} /></label>
            <label>{t("sourceText")}<textarea rows={7} value={drafts.source.text} disabled={formDisabled} aria-describedby="planning-source-limit"
              onChange={event => p.updateDrafts({ ...drafts, source: { ...drafts.source, text: event.target.value } })} /></label>
            <p id="planning-source-limit" className={styles.hint}>{t("sourceLimit", { count: points })}</p>
            {titlePoints > 200 && <p role="alert" className={styles.hint}>{t("titleLimit")}</p>}
            <div className={styles.actions}>
              <Button type="submit" variant="outline" disabled={formDisabled || !validSource || !sourceDirty}>{t("saveSource")}</Button>
              {loaded.source && <span className={styles.hint}>{t(sourceDirty ? "unsaved" : "saved")}</span>}
            </div>
          </form>
          <form className={styles.card} aria-labelledby="planning-brief" onSubmit={event => { event.preventDefault(); if (validBrief && !formDisabled) submitBrief(); }}>
            <h3 className={styles.cardHeading} id="planning-brief">{t("brief")}</h3>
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
            <h3 id="planning-result" tabIndex={-1}>{t("result")}</h3>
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
          disabled={!loaded.enabled || sourceDirty || briefDirty || p.outlineDirty || Boolean(pendingSave) || Boolean(pendingAttempt) ||
            waiting || pollInterrupted || error === "workspace_conflict" || error === "pending_expired"}
          pending={p.directionsPending} busy={busy}
          hasOutline={Boolean(loaded.workspace.outlineId || loaded.workspace.approvedOutlineId || p.candidateOutline)}
          saved={Boolean(loaded.directions && loaded.workspace.directionSetId === loaded.directions.id &&
            loaded.workspace.directionId === p.selectedDirectionId)}
          onRequest={() => void p.requestDirections()} onSelect={p.selectDirection} onSave={p.saveDirection} />}
        {hasOutlineStep && loaded.active && (
          <OutlineEditorPanel
            contentFirst={p.contentFirst}
            approvalStale={error === "workspace_conflict"}
            outlineDraft={p.outlineDraft}
            activeOutline={loaded.activeOutline}
            candidateOutline={p.candidateOutline}
            outlineIssues={loaded.outlineIssues}
            analysis={loaded.active}
            disabled={!loaded.enabled || sourceDirty || briefDirty || p.directionDirty || p.directionsPending || Boolean(pendingSave) || Boolean(pendingAttempt) ||
              waiting || pollInterrupted || error === "workspace_conflict" || error === "pending_expired"}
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
        {loaded.batch && <GenerationBatchPanel key={`${loaded.userId}:${loaded.workspace.approvedOutlineId ?? ""}`}
          projectId={projectId} artifactId={artifactId} userId={loaded.userId} capability={loaded.batch}
          approvedOutlineId={loaded.workspace.approvedOutlineId} workspaceVersion={loaded.workspace.version}
          disabled={dirty || busy || Boolean(pendingSave) || Boolean(candidate) || error === "workspace_conflict"}
          onArtifactsChanged={onArtifactsChanged} onBusyChange={setBatchBusy} />}
      </>}
    </>}
  </div>;
}
