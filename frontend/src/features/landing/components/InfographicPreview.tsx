import { ArrowDown, ArrowUpRight, Check, Leaf } from "lucide-react";
import { useTranslations } from "next-intl";
import type { SampleKind } from "../types";
import { POSTER_ICONS, PREVIEW_BARS } from "../constants";
import styles from "../landing.module.css";

export function InfographicPreview({ kind }: { kind: SampleKind }) {
  const t = useTranslations("landing.redesign.samples");
  const Icon = POSTER_ICONS[kind];
  return <div className={`${styles.samplePoster} ${styles[kind]}`}>
    <div className={styles.samplePosterTop}><span>INFOCRAFT</span><Icon size={14} aria-hidden="true" /></div>
    <h3>{t(`${kind}.title`)}</h3><p>{t(`${kind}.subtitle`)}</p>
    {kind === "process" && <div className={styles.processArt}>{PREVIEW_BARS.slice(0, 3).map((_, index) => <div key={index}><span>0{index + 1}</span><strong>{t(`steps.${index}`)}</strong><ArrowDown size={12} /></div>)}</div>}
    {kind === "data" && <div className={styles.dataArt}><div className={styles.donut}><span>68<small>%</small></span></div><div className={styles.bars}>{PREVIEW_BARS.map((height, index) => <i key={index} style={{ height: `${height}%` }} />)}</div></div>}
    {kind === "tips" && <div className={styles.tipsArt}><div className={styles.leafCircle}><Leaf size={53} strokeWidth={1.4} /></div>{PREVIEW_BARS.slice(0, 3).map((_, index) => <p key={index}><Check size={11} />{t(`tipsList.${index}`)}</p>)}</div>}
    {kind === "timeline" && <div className={styles.timelineArt}>{PREVIEW_BARS.slice(0, 3).map((_, index) => <div key={index}><span>0{index + 1}</span><div><strong>{t(`milestones.${index}`)}</strong><i /><i /></div></div>)}</div>}
    <div className={styles.samplePosterFooter}><span>{t("footer")}</span><ArrowUpRight size={13} /></div>
  </div>;
}
