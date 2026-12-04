"use client";

import { useMemo, useState } from "react";
import { useTranslations } from "next-intl";
import {
  ArrowDown,
  ArrowUp,
  CheckCircle2,
  ChevronRight,
  FileText,
  MoveRight,
  Plus,
  Trash2,
  AlertTriangle,
  Sparkles,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import type { Analysis, Outline, OutlineDraftContent, OutlineIssue, OutlineSection } from "./api";
import styles from "./outline.module.css";

type OutlineEditorPanelProps = {
  outlineDraft: OutlineDraftContent | null;
  activeOutline: Outline | null;
  candidateOutline: Outline | null;
  outlineIssues: OutlineIssue[];
  analysis: Analysis;
  disabled: boolean;
  busy: boolean;
  outlineWaiting: boolean;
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

export function OutlineEditorPanel({
  outlineDraft,
  activeOutline,
  candidateOutline,
  outlineIssues,
  analysis,
  disabled,
  busy,
  outlineWaiting,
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
  const [showReview, setShowReview] = useState(false);
  const [ackCustom, setAckCustom] = useState(false);
  const [ackAmbiguities, setAckAmbiguities] = useState(false);
  const [ackUnmet, setAckUnmet] = useState(false);

  const pages = outlineDraft?.pages ?? [];
  const isApproved = activeOutline?.status === "approved" && !outlineDirty;

  // Analysis lookup
  const factsMap = useMemo(() => {
    const map = new Map<string, string>();
    analysis.units.forEach(u => u.facts.forEach(f => map.set(f.id, f.literal)));
    return map;
  }, [analysis]);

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
    return pages.some(p => p.sections.some(s => s.origin === "user"));
  }, [pages]);

  const hasAmbiguities = analysis.ambiguities.length > 0;
  const hasUnmetNotes = analysis.unmetMustKeepNotes.length > 0;

  const totalSections = useMemo(() => {
    return pages.reduce((acc, p) => acc + p.sections.length, 0);
  }, [pages]);

  const pageBudgets = useMemo(() => {
    return pages.map(p => {
      const titleLen = Array.from(p.title).length;
      const sectionsLen = p.sections.reduce(
        (acc, s) => acc + Array.from(s.heading).length + Array.from(s.text).length,
        0
      );
      const total = titleLen + sectionsLen;
      return { total, isOver: total > 1200 };
    });
  }, [pages]);

  const hasOverBudgetPage = pageBudgets.some(b => b.isOver);

  const canApprove =
    missingRequiredUnits.length === 0 &&
    !hasOverBudgetPage &&
    pages.length >= 1 &&
    pages.length <= 5 &&
    totalSections <= 30 &&
    (!hasUserOrigin || ackCustom) &&
    (!hasAmbiguities || ackAmbiguities) &&
    (!hasUnmetNotes || ackUnmet);

  async function handleConfirmApprove() {
    const acks: string[] = [];
    if (hasUserOrigin) acks.push("custom_content");
    if (hasAmbiguities) acks.push("ambiguities");
    if (hasUnmetNotes) acks.push("unmet_notes");
    const ok = await onApprove(acks);
    if (ok) {
      setShowReview(false);
    }
  }

  // When outline is empty (no draft, no candidate, no active outline)
  if (!outlineDraft && !candidateOutline && !activeOutline) {
    return (
      <section className={styles.section} aria-labelledby="outline-heading">
        <header className={styles.header}>
          <div>
            <span className={styles.eyebrow}>{t("eyebrow")}</span>
            <h3 id="outline-heading">{t("title")}</h3>
            <p>{t("intro")}</p>
          </div>
        </header>
        <div className={styles.addPageRow}>
          <Button
            type="button"
            onClick={onGenerateOutline}
            disabled={disabled || busy || outlineWaiting}
          >
            <Sparkles size={16} aria-hidden="true" className="mr-2" />
            {t(outlineWaiting ? "generating" : "generateOutline")}
          </Button>
        </div>
      </section>
    );
  }

  return (
    <section className={styles.section} aria-labelledby="outline-heading">
      <header className={styles.header}>
        <div>
          <span className={styles.eyebrow}>{t("eyebrow")}</span>
          <h3 id="outline-heading">{t("title")}</h3>
          <p>{t("intro")}</p>
        </div>
        <div className={styles.statusBadges}>
          <span className={styles.badge} data-status={isApproved ? "approved" : "draft"}>
            {isApproved ? <CheckCircle2 size={14} aria-hidden="true" /> : <FileText size={14} aria-hidden="true" />}
            {t(isApproved ? "approved" : "saveDraft")}
          </span>
          <span className={styles.badge}>{t("pageCount", { count: pages.length })}</span>
          <span className={styles.badge}>{t("totalSections", { count: totalSections })}</span>
        </div>
      </header>

      {/* Issues and warnings banner */}
      {(missingRequiredUnits.length > 0 || hasOverBudgetPage || outlineIssues.length > 0) && (
        <div className={styles.issuesBanner} role="alert">
          {missingRequiredUnits.map(u => (
            <div key={u.id} className={styles.warningItem}>
              <AlertTriangle size={15} color="#e5484d" aria-hidden="true" />
              <span>{t("warnings.missingRequired", { unitId: u.text })}</span>
            </div>
          ))}
          {pageBudgets.map(
            (b, idx) =>
              b.isOver && (
                <div key={idx} className={styles.warningItem}>
                  <AlertTriangle size={15} color="#e5484d" aria-hidden="true" />
                  <span>{t("warnings.overBudget", { pageId: pages[idx].title || `Trang ${idx + 1}` })}</span>
                </div>
              )
          )}
        </div>
      )}

      {/* Pages list */}
      <div className={styles.pagesList}>
        {pages.map((page, pageIdx) => {
          const budget = pageBudgets[pageIdx] ?? { total: 0, isOver: false };
          return (
            <article key={page.id} className={styles.pageCard} aria-labelledby={`page-title-${page.id}`}>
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
                    {t("copyBudget", { count: budget.total })}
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
                      <Trash2 size={14} color="#e5484d" aria-hidden="true" />
                    </Button>
                  )}
                </div>
              </div>

              {/* Sections list inside page */}
              <div className={styles.sectionsList}>
                {page.sections.map((section, secIdx) => (
                  <div key={section.id} className={styles.sectionCard}>
                    <div className={styles.sectionHeader}>
                      <input
                        className={styles.headingInput}
                        aria-label={`${t("sectionHeading")} ${pageIdx + 1}.${secIdx + 1}`}
                        placeholder={t("sectionHeading")}
                        value={section.heading}
                        disabled={disabled || busy}
                        onChange={e => onUpdateSection(page.id, section.id, { heading: e.target.value })}
                      />
                      <div className={styles.sectionControls}>
                        <span className={styles.originBadge} data-origin={section.origin}>
                          {t(section.origin === "source" ? "originSource" : "originUser")}
                        </span>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={disabled || busy || secIdx === 0}
                          onClick={() => onMoveSection(page.id, section.id, "up")}
                          aria-label={t("movePageUp")}
                        >
                          <ArrowUp size={13} aria-hidden="true" />
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={disabled || busy || secIdx === page.sections.length - 1}
                          onClick={() => onMoveSection(page.id, section.id, "down")}
                          aria-label={t("movePageDown")}
                        >
                          <ArrowDown size={13} aria-hidden="true" />
                        </Button>
                        {pages.length > 1 && (
                          <select
                            className="text-xs border rounded px-1 py-0.5 bg-background text-foreground"
                            value=""
                            aria-label={t("moveSectionToPage")}
                            disabled={disabled || busy}
                            onChange={e => {
                              if (e.target.value) onMoveSection(page.id, section.id, e.target.value);
                            }}
                          >
                            <option value="">{t("moveSectionToPage")}</option>
                            {pages
                              .filter(p => p.id !== page.id)
                              .map((p, idx) => (
                                <option key={p.id} value={p.id}>
                                  {p.title || `Trang ${idx + 1}`}
                                </option>
                              ))}
                          </select>
                        )}
                        <Button
                          type="button"
                          variant="ghost"
                          size="sm"
                          disabled={disabled || busy || page.sections.length <= 1}
                          onClick={() => onRemoveSection(page.id, section.id)}
                          aria-label={t("deleteSection")}
                        >
                          <Trash2 size={13} color="#e5484d" aria-hidden="true" />
                        </Button>
                      </div>
                    </div>

                    <textarea
                      className={styles.sectionTextarea}
                      aria-label={`${t("sectionText")} ${pageIdx + 1}.${secIdx + 1}`}
                      placeholder={t("sectionText")}
                      value={section.text}
                      disabled={disabled || busy}
                      rows={2}
                      onChange={e => onUpdateSection(page.id, section.id, { text: e.target.value })}
                    />

                    {/* Unit and fact tags */}
                    {(section.unitIds.length > 0 || section.preservedFactIds.length > 0) && (
                      <div className={styles.tagsRow}>
                        {section.unitIds.map(uId => (
                          <span key={uId} className={styles.unitTag}>
                            {uId}
                          </span>
                        ))}
                        {section.preservedFactIds.map(fId => (
                          <span key={fId} className={styles.factTag}>
                            {factsMap.get(fId) ?? fId}
                          </span>
                        ))}
                      </div>
                    )}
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
          {outlineDirty && <span className="text-xs text-muted-foreground">Có thay đổi chưa lưu</span>}
        </div>
        <div className={styles.saveApproveGroup}>
          <Button
            type="button"
            variant="outline"
            disabled={disabled || busy || !outlineDirty}
            onClick={() => void onSaveDraft()}
          >
            {t(busy ? "saving" : "saveDraft")}
          </Button>
          <Button
            type="button"
            disabled={disabled || busy || Boolean(missingRequiredUnits.length > 0) || hasOverBudgetPage}
            onClick={() => setShowReview(true)}
          >
            {t(busy ? "approving" : "approve")}
          </Button>
        </div>
      </footer>

      {/* Approval review dialog */}
      {showReview && (
        <div className={styles.dialogOverlay} role="dialog" aria-modal="true" aria-labelledby="review-dialog-title">
          <div className={styles.dialogBox}>
            <h4 id="review-dialog-title">{t("reviewTitle")}</h4>
            <p>{t("reviewIntro")}</p>
            <p className="font-semibold text-foreground">
              {t("reviewPages", { pages: pages.length, sections: totalSections })}
            </p>

            <div className={styles.checklist}>
              {hasUserOrigin && (
                <label className={styles.checkItem}>
                  <input
                    type="checkbox"
                    checked={ackCustom}
                    onChange={e => setAckCustom(e.target.checked)}
                  />
                  <span>{t("ackUserContent")}</span>
                </label>
              )}
              {hasAmbiguities && (
                <label className={styles.checkItem}>
                  <input
                    type="checkbox"
                    checked={ackAmbiguities}
                    onChange={e => setAckAmbiguities(e.target.checked)}
                  />
                  <span>{t("ackAmbiguities")}</span>
                </label>
              )}
              {hasUnmetNotes && (
                <label className={styles.checkItem}>
                  <input
                    type="checkbox"
                    checked={ackUnmet}
                    onChange={e => setAckUnmet(e.target.checked)}
                  />
                  <span>{t("ackUnmetNotes")}</span>
                </label>
              )}
            </div>

            <div className={styles.dialogActions}>
              <Button type="button" variant="outline" onClick={() => setShowReview(false)}>
                {t("cancelReview")}
              </Button>
              <Button
                type="button"
                disabled={!canApprove || busy}
                onClick={() => void handleConfirmApprove()}
              >
                {t("confirmApprove")}
              </Button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
