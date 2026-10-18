import { useTranslations } from "next-intl";
import { Reveal } from "@/components/common/Reveal";
import { SectionHeading } from "@/components/common/SectionHeading";
import { ActionLink } from "@/components/common/ActionLink";
import { ROUTES } from "@/lib/constants/routes";
import { FEATURE_ITEMS, WORKFLOW_ITEMS } from "../constants";
import styles from "../landing.module.css";

export function FeatureHighlights() {
  const t = useTranslations("landing.redesign.features");
  return <section id="features" className={`${styles.container} ${styles.features}`} aria-label={t("label")}>
    {FEATURE_ITEMS.map(({ key, icon: Icon }, index) => <Reveal key={key} delay={index * 0.05}><article className={styles.featureCard}>
      <span className={styles.featureIcon}><Icon size={19} aria-hidden="true" /></span>
      <h2>{t(`${key}.title`)}</h2><p>{t(`${key}.description`)}</p>
    </article></Reveal>)}
  </section>;
}

export function WorkflowSection() {
  const t = useTranslations("landing.redesign.workflow");
  return <section id="workflow" className={styles.workflowSection}><div className={styles.container}>
    <Reveal><SectionHeading eyebrow={t("eyebrow")} title={t("title")} description={t("description")} /></Reveal>
    <div className={styles.workflowGrid}>{WORKFLOW_ITEMS.map(({ key, icon: Icon }, index) => <Reveal key={key} delay={index * 0.07}>
      <article className={styles.workflowCard}><div><span>0{index + 1}</span><Icon size={22} aria-hidden="true" /></div>
        <h3>{t(`${key}.title`)}</h3><p>{t(`${key}.description`)}</p>
      </article>
    </Reveal>)}</div>
    <div className="mt-7"><ActionLink href={ROUTES.editorDemo} variant="outline">{t("try")}</ActionLink></div>
  </div></section>;
}
