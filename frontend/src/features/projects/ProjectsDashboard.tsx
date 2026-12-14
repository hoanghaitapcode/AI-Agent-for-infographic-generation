"use client";

import { useHomeContext } from "@/components/layouts/HomeContext";
import { ProjectList } from "./components/ProjectList";
import styles from "./dashboard.module.css";

export function ProjectsDashboard() {
  const { query } = useHomeContext();
  return <main id="dashboard-main" className={styles.main}>
    <ProjectList query={query} />
  </main>;
}
