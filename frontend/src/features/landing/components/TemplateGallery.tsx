import { useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { Reveal } from "@/components/common/Reveal";
import { SectionHeading } from "@/components/common/SectionHeading";
import { ActionLink } from "@/components/common/ActionLink";
import { ROUTES } from "@/lib/constants/routes";
import { SAMPLE_FILTERS, SAMPLE_KINDS } from "../constants";
import type { SampleFilter } from "../types";
import { InfographicPreview } from "./InfographicPreview";
import styles from "../landing.module.css";

export function TemplateGallery({ embedded = false }: { embedded?: boolean }) {
  const t = useTranslations("landing");
  const [filter, setFilter] = useState<SampleFilter>("all");
  const kinds = filter === "all" ? SAMPLE_KINDS : SAMPLE_KINDS.filter(kind => kind === filter);
  return <section id="templates" className={embedded ? styles.embedded : `${styles.container} ${styles.templates}`} aria-labelledby="templates-title">
    <div className={styles.sectionTop}><div id="templates-title"><SectionHeading as={embedded ? "h1" : "h2"} eyebrow={t("redesign.gallery.eyebrow")} title={t("redesign.gallery.title")} /></div>
      <ActionLink href={embedded ? ROUTES.projects : "#start"} variant="ghost">
        {t(embedded ? "redesign.gallery.projects" : "redesign.gallery.create")}
      </ActionLink>
    </div>
    <div role="group" aria-label={t("filter")} className={styles.filters}>{SAMPLE_FILTERS.map(kind => <Button key={kind} type="button" variant={filter === kind ? "secondary" : "ghost"} size="sm" aria-pressed={filter === kind} onClick={() => setFilter(kind)}>{t(kind)}</Button>)}</div>
    <div className={styles.sampleGrid}>{kinds.map(kind => <Reveal key={kind}><article className={styles.sampleCard}>
      <InfographicPreview kind={kind} /><div className={styles.sampleMeta}><span>{t(kind)}</span><p>{t(`redesign.samples.${kind}.subtitle`)}</p></div>
    </article></Reveal>)}</div>
    <p className={styles.sampleNotice}>{t("redesign.gallery.notice")}</p>
  </section>;
}
