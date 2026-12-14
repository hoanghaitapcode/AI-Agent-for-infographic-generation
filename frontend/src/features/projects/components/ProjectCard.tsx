"use client";

import Link from "next/link";
import { useId, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { ArrowUpRight, Trash2 } from "lucide-react";
import { ActionMenu } from "@/components/common/ActionMenu";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { Button } from "@/components/ui/button";
import { projectRoute } from "@/lib/constants/routes";
import type { ProjectCardProps } from "../types";
import { formatDateTime } from "../utils";
import { ProjectThumbnail } from "./ProjectThumbnail";
import styles from "../dashboard.module.css";

export type { ProjectCardProps } from "../types";
export { formatDateTime } from "../utils";

export function ProjectCard({ project, onDelete }: ProjectCardProps) {
  const t = useTranslations("projects");
  const locale = useLocale();
  const [confirm, setConfirm] = useState(false);
  const headingId = useId();
  return <article className={styles.projectCard} aria-labelledby={headingId}>
    <ProjectThumbnail project={project} />
    <div className={styles.cardMeta}><h2 id={headingId}>{project.name}</h2>
      <p>{t("updatedAt", { date: formatDateTime(project.updatedAt, locale) })}</p>
    </div>
    <Button asChild size="sm" variant="ghost" className={styles.openProject}><Link href={projectRoute(project.id)} aria-describedby={headingId}>{t("dashboard.openWorkspace")}<ArrowUpRight aria-hidden="true" /></Link></Button>
    <div className={styles.cardMenu}><ActionMenu label={t("dashboard.projectActions", { name: project.name })}>
      <Button variant="ghost" className="justify-start text-destructive" onClick={() => setConfirm(true)}><Trash2 />{t("delete")}</Button>
    </ActionMenu></div>
    <ConfirmDialog open={confirm} onOpenChange={setConfirm} title={t("dashboard.deleteTitle")} description={t("deleteConfirm", { name: project.name })}
      confirmLabel={t("delete")} cancelLabel={t("cancel")} pendingLabel={t("deleting")} errorMessage={t("dashboard.deleteFailed")} onConfirm={() => onDelete(project.id)} />
  </article>;
}
