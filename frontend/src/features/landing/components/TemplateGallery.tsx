import { useState } from "react";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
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
    <div className={styles.sectionTop}>
      {embedded ? <div><h1 id="templates-title" className={styles.catalogTitle}>{t("redesign.gallery.catalogTitle")}</h1>
        <p className={styles.catalogIntro}>{t("redesign.gallery.catalogIntro")}</p></div>
        : <div id="templates-title"><SectionHeading eyebrow={t("redesign.gallery.eyebrow")} title={t("redesign.gallery.title")} /></div>}
      {embedded ? <Button asChild variant="outline"><Link href={ROUTES.projects}><ArrowLeft aria-hidden="true" />{t("redesign.gallery.projects")}</Link></Button>
        : <ActionLink href="#start" variant="ghost">{t("redesign.gallery.create")}</ActionLink>}
    </div>
    <div role="group" aria-label={t("filter")} className={styles.filters}>{SAMPLE_FILTERS.map(kind => <Button key={kind} type="button" variant={filter === kind ? "secondary" : "ghost"} size="sm" aria-pressed={filter === kind} onClick={() => setFilter(kind)}>{t(kind)}</Button>)}</div>
    {embedded && <p role="status" className={styles.catalogCount}>{t("redesign.gallery.catalogCount", { count: kinds.length })}</p>}
    <div className={styles.sampleGrid}>{kinds.map(kind => <article className={styles.sampleCard} key={kind}>
      <InfographicPreview kind={kind} /><div className={styles.sampleMeta}><span>{t(kind)}</span>{!embedded && <p>{t(`redesign.samples.${kind}.subtitle`)}</p>}</div>
    </article>)}</div>
    <p className={styles.sampleNotice}>{t("redesign.gallery.notice")}</p>
  </section>;
}
