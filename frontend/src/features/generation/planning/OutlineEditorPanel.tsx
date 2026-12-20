"use client";

import { EvidenceExcerpt } from "./EvidenceExcerpt";
import { copySize, reviewCoverage, restoreLine, sectionItems } from "./reviewCoverage";
import { EvidenceQuotes } from "./EvidenceQuotes";
import { useMemo, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import {
  ArrowDown,
  ArrowUp,
  CheckCircle2,
  FileText,
  Plus,
  Trash2,
  AlertTriangle,
  Sparkles,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/common/Modal";
import type { Analysis, Outline, OutlineDraftContent, OutlineIssue, OutlineSection, Source } from "./api";
import styles from "./outline.module.css";

type OutlineEditorPanelProps = {
  source?: Source | null;
  onDraftChange?: (draft: OutlineDraftContent) => void;
  contentFirst?: boolean;
  approvalStale?: boolean;
  outlineDraft: OutlineDraftContent | null;
  activeOutline: Outline | null;
  candidateOutline: Outline | null;
  outlineIssues: OutlineIssue[];
  analysis: Analysis;
  disabled: boolean;
  busy: boolean;
  outlineWaiting: boolean;
  outlineInterrupted?: boolean;
  outlineDirty: boolean;
  onGenerateOutline: () => void;
  onSaveDraft: () => Promise<boolean>;
  onApprove: (acknowledgments: string[]) => Promise<boolean>;
  onUpdateTitle: (pageId: string, title: string) => void;
  onAddPage: () => void;
  onRemovePage: (pageId: string) => void;
  onMovePage: (pageId: string, direction: "up" | "down") => void;
  onAddSection: (pageId: string) => void;
  onRemoveSection: (pageId: string, sectionId: string) => void;
  onMoveSection: (fromPageId: string, sectionId: string, direction: "up" | "down" | string) => void;
  onUpdateSection: (pageId: string, sectionId: string, patch: Partial<OutlineSection>) => void;
};

const emptyPages: OutlineDraftContent["pages"] = [];

export function OutlineEditorPanel({
  source, onDraftChange,
  contentFirst = false,
  approvalStale = false,
  outlineDraft,
  activeOutline,
  candidateOutline,
  outlineIssues,
  analysis,
  disabled,
  busy,
  outlineWaiting,
  outlineInterrupted,
  outlineDirty,
  onGenerateOutline,
  onSaveDraft,
  onApprove,
  onUpdateTitle,
  onAddPage,
  onRemovePage,
  onMovePage,
  onAddSection,
  onRemoveSection,
  onMoveSection,
  onUpdateSection,
}: OutlineEditorPanelProps) {
  const t = useTranslations("outline");
  const g = useTranslations("generation.guided");
  const planning = useTranslations("planning");
  const approvalButton = useRef<HTMLButtonElement>(null);
  const [showReview, setShowReview] = useState(false);
  const [ackCustom, setAckCustom] = useState(false);
  const [ackAmbiguities, setAckAmbiguities] = useState(false);
  const [ackUnmet, setAckUnmet] = useState(false);
  const [approvalFailed, setApprovalFailed] = useState(false);

  const pages = outlineDraft?.pages ?? emptyPages;
  const isApproved = activeOutline?.status === "approved" && !outlineDirty && !approvalStale;

  // Analysis lookup
  const factsMap = useMemo(() => {
    const map = new Map<string, string>();
    analysis.units.forEach(u => u.facts?.forEach(f => map.set(f.id, f.literal)));
    return map;
  }, [analysis]);
  const unitsMap = useMemo(() => new Map(analysis.units.map(unit => [unit.id, unit.text])), [analysis]);

  // Coverage and budget calculations
  const coveredUnits = useMemo(() => {
    const set = new Set<string>();
    pages.forEach(p => p.sections.forEach(s => s.unitIds.forEach(u => set.add(u))));
    return set;
  }, [pages]);

  const missingRequiredUnits = useMemo(() => {
    return analysis.units.filter(u => u.priority === "required" && !coveredUnits.has(u.id));
  }, [analysis, coveredUnits]);

  const hasUserOrigin = useMemo(() => {
    const edited = (origin?: string) => origin === "user" || origin === "user_edited";
    return pages.some(page => edited(page.titleOrigin) || page.sections.some(section =>
      edited(section.origin) || sectionItems(section).some(item => edited(item.origin))));
  }, [pages]);

  const hasAmbiguities = analysis.ambiguities?.length > 0;
  const hasUnmetNotes = analysis.unmetMustKeepNotes?.length > 0;

  const totalSections = useMemo(() => {
    return pages.reduce((acc, p) => acc + p.sections.length, 0);
  }, [pages]);

  const structured = outlineDraft?.schemaVersion === "structured-v2";
  const review = useMemo(() => structured && outlineDraft ? reviewCoverage(analysis, outlineDraft) : null,
    [analysis, structured, outlineDraft]);
  const points = useMemo(() => Array.from(source?.text ?? ""), [source]);
  const pageBudgets = pages.map(page => {
    const total = copySize(page);
    return { total, isOver: total > (outlineDraft?.pagePlan?.budget ?? 1200) };
  });
  const acknowledged = outlineDraft?.acknowledgments?.includes("unmet_notes");
  const blocked = approvalStale || outlineDirty || !activeOutline || isApproved || outlineIssues.some(issue => issue.severity === "error") ||
    pages.some(page => !page.sections.length) || review?.required.some(row => !row.present) ||
    review?.pending.some(row => !row.custom || !acknowledged);

  const hasOverBudgetPage = pageBudgets.some(b => b.isOver);
  const storedWarnings = outlineDirty ? [] : outlineIssues.filter(issue =>
    issue.code === "optional_unit_omitted" || issue.code === "repetition_undeclared");

  const canApprove = !blocked &&
    (structured || missingRequiredUnits.length === 0) &&
    !hasOverBudgetPage &&
    pages.length >= 1 &&
    pages.length <= 5 &&
    totalSections <= 30 &&
    (!hasUserOrigin || ackCustom) &&
    (!hasAmbiguities || ackAmbiguities) &&
    (!hasUnmetNotes || ackUnmet);

  async function handleConfirmApprove() {
    setApprovalFailed(false);
    const acks: string[] = [];
    if (hasUserOrigin) acks.push("custom_content");
    if (hasAmbiguities) acks.push("ambiguities");
    if (hasUnmetNotes || acknowledged) acks.push("unmet_notes");
    const ok = await onApprove(acks);
    if (ok) setShowReview(false);
    else setApprovalFailed(true);
  }

  // When outline is empty (no draft, no candidate, no active outline)
  if (!outlineDraft && !candidateOutline && !activeOutline) {
    return (
      <section className={styles.section} aria-labelledby="outline-heading">
        <header className={styles.header}>
          <div>
            <h3 id="outline-heading" tabIndex={-1}>{t("title")}</h3>
            <p>{outlineInterrupted ? planning("pollInterrupted") : t(contentFirst ? "contentIntro" : "intro")}</p>
          </div>
        </header>
        <div className={styles.addPageRow}>
          <Button
            type="button"
            className={styles.primaryAction}
            onClick={onGenerateOutline}
            disabled={disabled || busy || outlineWaiting}
          >
            <Sparkles size={16} aria-hidden="true" className="mr-2" />
            {outlineInterrupted ? planning("checkStatus") : t(outlineWaiting ? "generating" : contentFirst ? "generateFromAnalysis" : "generateOutline")}
          </Button>
        </div>
      </section>
    );
  }

  return (
    <section className={styles.section} aria-labelledby="outline-heading">
      <header className={styles.header}>
        <div>
          <h3 id="outline-heading" tabIndex={-1}>{t("title")}</h3>
          <p>{t(contentFirst ? "contentIntro" : "intro")}</p>
        </div>
        <div className={styles.statusBadges}>
          <span className={styles.badge} data-status={isApproved ? "approved" : "draft"}>
            {isApproved ? <CheckCircle2 size={14} aria-hidden="true" /> : <FileText size={14} aria-hidden="true" />}
            {t(isApproved ? contentFirst ? "contentApproved" : "approved" : "draft")}
          </span>
          <span className={styles.badge}>{t("pageCount", { count: pages.length })}</span>
          <span className={styles.badge}>{t("totalSections", { count: totalSections })}</span>
        </div>
      </header>

      {outlineDraft?.pagePlan && <p className="text-sm">{outlineDraft.pagePlan.reason}</p>}
      {outlineDraft?.pagePlan && !outlineDirty && outlineIssues.map((issue, index) =>
        <p key={index} className="text-sm" role="status">{issue.message}</p>)}
      {review && outlineDraft && (review.required.length > 0 || review.notes.length > 0) &&
        <div className={styles.coverage} aria-live="polite">
          <strong>{t("coverage")}</strong>
          {[...review.required.map(({unit, locations, present}) => ({
            note:unit.text, evidence:unit.evidence, locations, present, custom:false,
            restore:review.deleted.find(item => item.unitIds.includes(unit.id)),
          })), ...review.notes].map(({note, evidence, locations, present, custom, restore}, index) => (
            <div key={index}>
              <p className={present || custom && acknowledged ? "" : "text-destructive"}>
                {present ? note : custom && acknowledged ? note + " · " + t("unverified") :
                  evidence?.length ? t("warnings.missingRequired", {unitId:note}) : t("missingSource", {text:note})}
              </p>
              {locations.map(({page, section, position}) =>
                <a key={section.id} href={`#section-${section.id}`} className="mr-3 underline">
                  {t("location", {page, section: section.heading || position})}
                </a>)}
              {!!evidence?.length && <details>
                <summary>{t("evidence")}</summary>
                {evidence.map((ev, i) => source && source.id === ev.sourceId ?
                  <EvidenceExcerpt key={i} evidence={ev} source={source} points={points} /> :
                  <blockquote key={i}>{ev.quote} · {ev.sourceId} [{ev.start}–{ev.end})</blockquote>)}
              </details>}
              {!present && restore && onDraftChange && <button type="button" className="underline"
                disabled={disabled || busy} onClick={() => onDraftChange(restoreLine(outlineDraft, restore))}>
                {t("restoreSource", {text:note})}
              </button>}
            </div>
          ))}
          {onDraftChange && review.pending.some(row => row.custom) && <label>
            <input type="checkbox" disabled={disabled || busy} checked={!!acknowledged}
              onChange={event => {
                const rest = (outlineDraft.acknowledgments ?? []).filter(key => key !== "unmet_notes");
                onDraftChange({...outlineDraft, acknowledgments:event.target.checked ? [...rest,"unmet_notes"] : rest});
              }} /> {t("customNote")}
          </label>}
        </div>}
      {/* Issues and warnings banner */}
      {((!structured && missingRequiredUnits.length > 0) || hasOverBudgetPage || storedWarnings.length > 0) && (
        <div className={styles.issuesBanner} role="alert">
          {!structured && missingRequiredUnits.map(u => (
            <div key={u.id} className={styles.warningItem}>
              <AlertTriangle size={15} aria-hidden="true" />
              <span>{t("warnings.missingRequired", { unitId: u.text })}</span>
            </div>
          ))}
          {pageBudgets.map(
            (b, idx) =>
              b.isOver && (
                <div key={idx} className={styles.warningItem}>
                  <AlertTriangle size={15} aria-hidden="true" />
                  <span>{t("warnings.overBudget", { pageId: pages[idx].title || t("pageNumber", { count: idx + 1 }) })}</span>
                </div>
              )
          )}
          {storedWarnings.map((issue, index) => <div key={index} className={styles.warningItem}>
            <AlertTriangle size={15} aria-hidden="true" />
            <span>{t(`warnings.${issue.code}`)} {issue.unitId && unitsMap.get(issue.unitId)}</span>
          </div>)}
        </div>
      )}

      {/* Pages list */}
      <div className={styles.pagesList}>
        {pages.map((page, pageIdx) => {
          const budget = pageBudgets[pageIdx] ?? { total: 0, isOver: false };
          return (
            <article key={page.id} className={styles.pageCard} aria-label={t("pageNumber", { count: pageIdx + 1 })}>
              <div className={styles.pageHeader}>
                <div className={styles.pageTitleArea}>
                  <span className={styles.pageNumber}>{pageIdx + 1}</span>
                  <input
                    id={`page-title-${page.id}`}
                    className={styles.titleInput}
                    aria-label={t("pageTitle")}
                    value={page.title}
                    disabled={disabled || busy}
                    onChange={e => onUpdateTitle(page.id, e.target.value)}
                  />
                </div>
                <div className={styles.pageActions}>
                  <span className={styles.copyCounter} data-overflow={budget.isOver}>
                    {outlineDraft?.pagePlan ? budget.total + " / " + outlineDraft.pagePlan.budget : t("copyBudget", { count: budget.total })}
                  </span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={disabled || busy || pageIdx === 0}
                    onClick={() => onMovePage(page.id, "up")}
                    aria-label={`${t("movePageUp")} ${page.title}`}
                  >
                    <ArrowUp size={14} aria-hidden="true" />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={disabled || busy || pageIdx === pages.length - 1}
                    onClick={() => onMovePage(page.id, "down")}
                    aria-label={`${t("movePageDown")} ${page.title}`}
                  >
                    <ArrowDown size={14} aria-hidden="true" />
                  </Button>
                  {pages.length > 1 && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={disabled || busy}
                      onClick={() => onRemovePage(page.id)}
                      aria-label={`${t("deletePage")} ${page.title}`}
                    >
                      <Trash2 size={14} className="text-destructive" aria-hidden="true" />
                    </Button>
                  )}
                </div>
              </div>

              {!page.sections.length && <p role="alert">{t("emptyPage")}</p>}
              <div className={styles.sectionsList}>
                {page.sections.map((section, secIdx) => (
                  <div key={section.id} id={`section-${section.id}`} tabIndex={-1} className={styles.sectionCard}>
                    {review?.required.filter(row => row.locations.some(loc => loc.section.id === section.id))
                      .flatMap(row => row.missing).map(fact =>
                        <p key={fact.id} role="alert" className="text-destructive">{t("missingLiteral", {text:fact.literal})}</p>)}
                    <div className={styles.sectionHeader}>
                      <input
                        className={styles.headingInput}
                        aria-label={t("sectionHeading")}
                        placeholder={t("sectionHeading")}
                        value={section.heading}
                        disabled={disabled || busy}
                        onChange={e => onUpdateSection(page.id, section.id, { heading: e.target.value, ...(structured && {origin:"user_edited"}) })}
                      />
                      <div className={styles.sectionControls}>
                        <span className={styles.originBadge} data-origin={section.origin}>
                          {section.origin === "user_edited" ? t("unverified") : section.origin === "ai_enriched" ? g("ai") : t(section.origin === "source" ? "originSource" : "originUser")}
                        </span>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={disabled || busy || secIdx === 0}
                          onClick={() => onMoveSection(page.id, section.id, "up")}
                          aria-label={t("moveSectionUp")}
                        >
                          <ArrowUp size={13} aria-hidden="true" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={disabled || busy || secIdx === page.sections.length - 1}
                          onClick={() => onMoveSection(page.id, section.id, "down")}
                          aria-label={t("moveSectionDown")}
                        >
                          <ArrowDown size={13} aria-hidden="true" />
                        </Button>
                        {pages.length > 1 && (
                          <select
                            className={styles.moveSection}
                            value=""
                            aria-label={t("moveSectionToPage")}
                            disabled={disabled || busy}
                            onChange={e => {
                              if (e.target.value) onMoveSection(page.id, section.id, e.target.value);
                            }}
                          >
                            <option value="">{t("moveSectionToPage")}</option>
                            {pages.map((p, idx) => p.id !== page.id && (
                                <option key={p.id} value={p.id}>
                                  {p.title || t("pageNumber", { count: idx + 1 })}
                                </option>
                              ))}
                          </select>
                        )}
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={disabled || busy || (!structured && page.sections.length <= 1)}
                          onClick={() => onRemoveSection(page.id, section.id)}
                          aria-label={t("deleteSection")}
                        >
                          <Trash2 size={13} className="text-destructive" aria-hidden="true" />
                        </Button>
                      </div>
                    </div>

                    {outlineDraft?.schemaVersion === "structured-v2" ? <>
                      {(["textLabels", "dialogues"] as const).map(field => {
                        const items = section[field] ?? [];
                        return items.map((item, index) => (
                          <div className="grid min-w-0 gap-1 text-xs" key={item.id}>
                            <div className="flex items-center justify-between gap-2">
                              <label htmlFor={`line-${item.id}`}>
                                {g(field)} · {item.origin === "ai_enriched" ? g("ai") :
                                  t(item.origin === "source" ? "originSource" : "unverified")}
                              </label>
                              <Button type="button" variant="ghost" size="sm" disabled={disabled || busy}
                                aria-label={t(field === "textLabels" ? "removeLabel" : "removeDialogue", {index:index + 1})}
                                onClick={() => {
                                  if (items.length === 1 && !section.heading && !section.visualDescription &&
                                    !section[field === "textLabels" ? "dialogues" : "textLabels"]?.length) {
                                    onRemoveSection(page.id, section.id);
                                  } else {
                                    onUpdateSection(page.id, section.id, {[field]:items.filter(row => row.id !== item.id)});
                                  }
                                }}>
                                <Trash2 size={13} aria-hidden="true" />
                              </Button>
                            </div>
                            <textarea id={`line-${item.id}`} className={styles.sectionTextarea} value={item.text}
                              rows={2} disabled={disabled || busy} aria-invalid={!item.text.trim()}
                              onChange={e => onUpdateSection(page.id, section.id, {
                                origin:"user_edited",
                                [field]:items.map(value => value.id === item.id ? {...value, text:e.target.value, origin:"user_edited"} : value),
                              })} />
                            {!item.text.trim() && <p className="text-destructive">{t("blank")}</p>}
                            {!!item.evidence?.length && <details>
                              <summary className="cursor-pointer">{t(item.origin === "source" ? "evidence" : "original")}</summary>
                              <EvidenceQuotes item={item} />
                            </details>}
                          </div>
                        ));
                      })}
                      {outlineDraft.pagePlan?.textMode !== "none" && <div className="flex flex-wrap gap-1">
                        {(["textLabels", "dialogues"] as const).map(field =>
                          <Button type="button" variant="ghost" size="sm" key={field} disabled={disabled || busy}
                            onClick={() => onUpdateSection(page.id, section.id, {
                              origin:"user_edited",
                              [field]:[...section[field] ?? [], {
                                id:"line-" + crypto.randomUUID(), origin:"user_edited", text:"", unitIds:[], preservedFactIds:[],
                              }],
                            })}>
                            <Plus size={13} aria-hidden="true" />
                            {t(field === "textLabels" ? "addLabel" : "addDialogue")}
                          </Button>)}
                      </div>}
                      {section.visualDescription && <p className="text-sm">{g("visual")} · {section.visualDescription}</p>}
                    </> : <textarea
                      className={styles.sectionTextarea}
                      aria-label={t("sectionText")}
                      placeholder={t("sectionText")}
                      value={section.text}
                      disabled={disabled || busy}
                      rows={2}
                      onChange={e => onUpdateSection(page.id, section.id, { text: e.target.value })}
                    />}

                    {!structured && section.preservedFactIds.length > 0 && (
                      <div className={styles.tagsRow}>
                        {section.preservedFactIds.filter(fId => factsMap.has(fId)).map(fId => (
                          <span key={fId} className={styles.factTag}>
                            {factsMap.get(fId)}
                          </span>
                        ))}
                      </div>
                    )}
                    {section.unitIds.some(id => unitsMap.has(id)) && <details className={styles.sectionSources}>
                      <summary>{t("linkedPoints")}</summary>
                      <ul>{section.unitIds.filter(uid => unitsMap.has(uid)).map(uid => <li key={uid}>{unitsMap.get(uid)}</li>)}</ul>
                    </details>}
                  </div>
                ))}
              </div>

              {page.sections.length < 30 && totalSections < 30 && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className={styles.addSectionBtn}
                  disabled={disabled || busy}
                  onClick={() => onAddSection(page.id)}
                >
                  <Plus size={14} aria-hidden="true" className="mr-1" />
                  {t("addSection")}
                </Button>
              )}
            </article>
          );
        })}
      </div>

      {pages.length < 5 && (
        <div className={styles.addPageRow}>
          <Button
            type="button"
            variant="outline"
            disabled={disabled || busy}
            onClick={onAddPage}
          >
            <Plus size={15} aria-hidden="true" className="mr-1" />
            {t("addPage")}
          </Button>
        </div>
      )}

      {/* Footer action buttons */}
      <footer className={styles.footerActions}>
        <div className="flex items-center gap-2">
          {outlineDirty && <span className="text-sm text-muted-foreground">
            {t(activeOutline?.status === "approved" ? "needsApproval" : "unsaved")}
          </span>}
        </div>
        <div className={styles.saveApproveGroup}>
          <Button
            type="button"
            variant="outline"
            disabled={disabled || busy || (!outlineDirty && !candidateOutline)}
            onClick={() => void onSaveDraft()}
          >
            {t(busy ? "saving" : "saveDraft")}
          </Button>
          {(!contentFirst || structured || activeOutline?.contentHashVersion === "v2") && !isApproved && <Button
            ref={approvalButton}
            className={styles.primaryAction}
            type="button"
            disabled={disabled || busy || blocked || (!structured && missingRequiredUnits.length > 0) || hasOverBudgetPage}
            onClick={() => {
              setAckCustom(false);
              setAckAmbiguities(false);
              setAckUnmet(false);
              setApprovalFailed(false);
              setShowReview(true);
            }}
          >
            {t(busy ? "approving" : "approve")}
          </Button>}
        </div>
      </footer>

      <Modal open={showReview && !approvalStale} onOpenChange={setShowReview} busy={busy}
        title={t("reviewTitle")} description={t(contentFirst ? "contentReviewIntro" : "reviewIntro")} returnFocusRef={approvalButton}
        footer={<div className={styles.dialogActions}>
          <Button type="button" variant="outline" disabled={busy} onClick={() => setShowReview(false)}>{t("cancelReview")}</Button>
          <Button type="button" className={styles.primaryAction} disabled={disabled || !canApprove || busy} onClick={() => void handleConfirmApprove()}>
            {t("confirmApprove")}
          </Button>
        </div>}>
        <p className={styles.reviewSummary}>{t("reviewPages", { pages: pages.length, sections: totalSections })}</p>
        {contentFirst && <div className="grid gap-3 whitespace-pre-wrap text-sm [overflow-wrap:anywhere]">
          {outlineDraft?.brief && <div>
            <strong>{outlineDraft.brief.topic}</strong>
            <p>{outlineDraft.brief.mainMessage}</p>
            <p>{outlineDraft.brief.audience} · {planning(outlineDraft.brief.goal)} · {outlineDraft.brief.contentLanguage}</p>
            {!!outlineDraft.brief.mustKeepNotes?.length && <p>{g("notes")} · {outlineDraft.brief.mustKeepNotes.join(", ")}</p>}
          </div>}
          {pages.map((page,index) => <div key={page.id}>
            <strong>{index + 1}. {page.title}</strong>
            {page.sections.map(section => <div key={section.id}>
              {section.heading && <b>{section.heading}</b>}
              {section.text && <p>{section.text}</p>}
              {sectionItems(section).map(item => <p key={item.id}>
                {item.text} {item.origin === "ai_enriched" && <small>· {g("ai")}</small>}
              </p>)}
            </div>)}
          </div>)}
        </div>}
        <div className={styles.checklist}>
          {hasUserOrigin && <label className={styles.checkItem}>
            <input type="checkbox" disabled={busy} checked={ackCustom} onChange={e => setAckCustom(e.target.checked)} />
            <span>{t("ackUserContent")}</span>
          </label>}
          {hasAmbiguities && <label className={styles.checkItem}>
            <input type="checkbox" disabled={busy} checked={ackAmbiguities} onChange={e => setAckAmbiguities(e.target.checked)} />
            <span>{t("ackAmbiguities")}</span>
          </label>}
          {hasUnmetNotes && <label className={styles.checkItem}>
            <input type="checkbox" disabled={busy} checked={ackUnmet} onChange={e => setAckUnmet(e.target.checked)} />
            <span>{t("ackUnmetNotes")}</span>
          </label>}
        </div>
        {approvalFailed && <p role="alert" className={styles.reviewError}>{t("approveFailed")}</p>}
      </Modal>
    </section>
  );
}
