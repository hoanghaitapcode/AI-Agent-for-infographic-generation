import { useTranslations } from "next-intl";
import type { Evidence, Source } from "./api";
import styles from "./planning.module.css";

export function EvidenceExcerpt({ evidence, source, points }: { evidence: Evidence; source: Source; points: string[] }) {
  const t = useTranslations("planning");
  const { start, end, quote } = evidence;
  if (evidence.sourceId !== source.id || !Number.isInteger(start) || !Number.isInteger(end) ||
    start < 0 || end <= start || end > points.length || points.slice(start, end).join("") !== quote) {
    return <p>{t("invalidEvidence")}</p>;
  }
  return <blockquote className={styles.excerpt}>
    {start > 70 && "…"}{points.slice(Math.max(0, start - 70), start).join("")}
    <mark>{quote}</mark>
    {points.slice(end, end + 70).join("")}{end + 70 < points.length && "…"}
  </blockquote>;
}
