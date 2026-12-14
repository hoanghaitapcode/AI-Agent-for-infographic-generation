import { useTranslations } from "next-intl";
import { FEATURE_ITEMS, WORKFLOW_ITEMS } from "../constants";
import styles from "../landing.module.css";

export function FeatureHighlights() {
  const t = useTranslations("landing.redesign.features");
  return <section id="features" className={`${styles.container} ${styles.features}`} aria-labelledby="features-title">
    <h2 id="features-title" className={styles.sectionTitle}>{t("label")}</h2>
    <div>{FEATURE_ITEMS.map(({ key, icon: Icon }) => <article className={styles.featureRow} key={key}>
      <Icon size={20} className={styles.featureIcon} aria-hidden="true" />
      <h3>{t(`${key}.title`)}</h3><p>{t(`${key}.description`)}</p>
    </article>)}</div>
  </section>;
}

export function WorkflowSection() {
  const t = useTranslations("landing.redesign.workflow");
  return <section id="workflow" className={styles.workflowSection} aria-labelledby="workflow-title"><div className={styles.container}>
    <div><h2 id="workflow-title" className={styles.sectionTitle}>{t("title")}</h2><p className={styles.sectionDescription}>{t("description")}</p></div>
    <ol className={styles.workflowList}>{WORKFLOW_ITEMS.map(key => <li key={key}>
      <h3>{t(`${key}.title`)}</h3><p>{t(`${key}.description`)}</p>
    </li>)}</ol>
  </div></section>;
}
