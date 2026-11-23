"use client";

import { TemplateGallery } from "@/features/landing/components/TemplateGallery";
import styles from "@/features/projects/dashboard.module.css";

export function WorkspaceTemplates() {
  return <main className={styles.main}><TemplateGallery embedded /></main>;
}
