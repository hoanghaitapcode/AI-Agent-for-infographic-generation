import { useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { useCapability } from "@/features/images/useCapability";
import { ArrowRight, BarChart3, Check, GitCompareArrows, List, ListOrdered, Milestone } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/common/Modal";
import type { Analysis, Direction, DirectionSet, Source } from "./api";
import { EvidenceExcerpt } from "./EvidenceExcerpt";
import { directionColors } from "./presets";
import styles from "./directions.module.css";

const formatIcons = { list: List, process: ListOrdered, timeline: Milestone, comparison: GitCompareArrows, statistics: BarChart3 };

export function DirectionsPanel({ analysis, source, directionSet, selectedId, savedId, savedDirection, disabled, pending, busy, hasOutline, saved, onRequest, onSelect, onSave }: {
  analysis: Analysis;
  source: Source;
  directionSet: DirectionSet | null;
  selectedId: string | null;
  savedId: string | null;
  savedDirection: Direction | null;
  disabled: boolean;
  pending: boolean;
  busy: boolean;
  hasOutline: boolean;
  saved: boolean;
  onRequest: () => void;
  onSelect: (id: string | null) => void;
  onSave: () => Promise<boolean>;
}) {
  const t = useTranslations("directions");
  const { layouts } = useCapability();
  const locale = useLocale() === "vi" ? "vi" : "en";
  const [confirmOpen, setConfirmOpen] = useState(false);
  const savedRadio = useRef<HTMLInputElement | null>(null);
  const points = Array.from(source.text);

  async function save() {
    if (await onSave()) setConfirmOpen(false);
  }

  function cancel() {
    setConfirmOpen(false);
    onSelect(savedId);
  }

  return <section className={styles.section} aria-labelledby="direction-heading">
    <header className={styles.header}>
      <div>
        <h3 id="direction-heading" tabIndex={-1}>{t("title")}</h3>
        <p>{t("intro")}</p>
      </div>
      {directionSet && <span className={styles.count}>{t("count", { count: directionSet.options.length })}</span>}
    </header>

    {!directionSet ? <div className={styles.empty}>
      <ListOrdered size={28} strokeWidth={1.5} aria-hidden="true" />
      <p>{t(pending ? "pending" : "empty")}</p>
      <Button type="button" variant="outline" disabled={disabled || busy} onClick={onRequest}>
        {t(pending ? "retry" : "suggest")}<ArrowRight size={16} aria-hidden="true" />
      </Button>
    </div> : <>
      <fieldset className={styles.fieldset} disabled={disabled || busy || pending}>
        <legend className={styles.legend}>{t("choose")}</legend>
        <div className={styles.options}>
          {directionSet.options.map((option, index) => {
            const Icon = formatIcons[option.format];
            const layout = layouts?.find(item => item.id === option.layoutId);
            return <article className={styles.option} key={option.id} data-selected={selectedId === option.id}>
              <label className={styles.choice} htmlFor={`direction-${option.id}`}>
                <span className={styles.topline}>
                  <span className={styles.icon}><Icon size={23} strokeWidth={1.6} aria-hidden="true" /></span>
                  <input id={`direction-${option.id}`} type="radio" name="planning-direction"
                    ref={savedId === option.id ? savedRadio : undefined}
                    value={option.id} checked={selectedId === option.id}
                    aria-describedby={`direction-reason-${option.id}`} onChange={() => onSelect(option.id)} />
                </span>
                <span className={styles.title}>{t(`format.${option.format}`)}</span>
                {layout && <span className={styles.reason}>{layout[locale]}</span>}
                <span className={styles.recommendation}>{index === 0 ? t("recommended") : t("alternative")}</span>
                <span className={styles.reason} id={`direction-reason-${option.id}`}>{option.reason}</span>
                <span className={styles.presets}>
                  <span>{t(`style.${option.style}`)}</span>
                  <span className={styles.palette}><i data-palette={option.palette} style={{ background: directionColors[option.palette] }} aria-hidden="true" />{t(`palette.${option.palette}`)}</span>
                </span>
              </label>
              <details className={styles.support}>
                <summary>{t("support", { count: option.supportingUnitIds.length })}</summary>
                <ul>{option.supportingUnitIds.map(id => {
                  const unit = analysis.units.find(item => item.id === id);
                  return unit ? <li key={id}>
                    <p>{unit.text}</p>
                    {unit.evidence.map((evidence, evidenceIndex) =>
                      <EvidenceExcerpt key={evidenceIndex} evidence={evidence} source={source} points={points} />)}
                  </li> : null;
                })}</ul>
              </details>
            </article>;
          })}
        </div>
      </fieldset>

      {directionSet.unavailable.length > 0 && <details className={styles.unavailable}>
        <summary>{t("otherFormats")}</summary>
        <ul>{directionSet.unavailable.map(item => <li key={item.format}>
          <strong>{t(`format.${item.format as Direction["format"]}`)}</strong><p>{item.reason}</p>
        </li>)}</ul>
      </details>}

      <footer className={styles.footer}>
        <div>
          <p role="status" className={styles.status}>
            {busy ? t("saving") : saved ? <><Check size={17} aria-hidden="true" />{t("saved")}</> : t(selectedId ? "selectionPending" : "selectionRequired")}
          </p>
          {savedDirection && !saved && <p className={styles.status}>{t("currentChoice", { format: t(`format.${savedDirection.format}`) })}</p>}
        </div>
        <Button type="button" disabled={disabled || busy || !selectedId || saved} onClick={() => {
          if (hasOutline && !saved) setConfirmOpen(true);
          else void save();
        }}>{t("save")}<ArrowRight size={16} aria-hidden="true" /></Button>
      </footer>
    </>}
    <Modal open={confirmOpen} onOpenChange={open => { if (!open && !busy) cancel(); }}
      title={t("confirmTitle")} description={t("confirmDescription")} busy={busy} returnFocusRef={savedRadio}>
      <div className={styles.confirmActions}>
        <Button type="button" variant="outline" disabled={busy} onClick={cancel}>{t("cancel")}</Button>
        <Button type="button" disabled={busy} onClick={() => void save()}>{t(busy ? "saving" : "confirm")}</Button>
      </div>
    </Modal>
  </section>;
}
