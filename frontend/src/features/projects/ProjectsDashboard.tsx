"use client";

import { useTranslations } from "next-intl";
import { useHomeContext } from "@/components/layouts/HomeContext";
import { ProjectList } from "./components/ProjectList";
import styles from "./dashboard.module.css";

export function ProjectsDashboard() {
  const t = useTranslations("projects.dashboard");
  const { query, setQuery } = useHomeContext();
  return <main id="dashboard-main" className={styles.main}>
    <header className={styles.welcome}><h1>{t("title")}</h1><p>{t("description")}</p></header>
    <ProjectList query={query} onClearQuery={() => setQuery("")} />
  </main>;
}
