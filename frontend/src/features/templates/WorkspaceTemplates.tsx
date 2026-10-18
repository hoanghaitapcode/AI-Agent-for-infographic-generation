"use client";

import { TemplateGallery } from "@/features/landing/components/TemplateGallery";
import { ROUTES } from "@/lib/constants/routes";
import styles from "@/features/projects/dashboard.module.css";

export function WorkspaceTemplates() {
  return <main className={styles.main}><TemplateGallery embedded demoHref={ROUTES.workspaceDemo} /></main>;
}
