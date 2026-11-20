"use client";

import Link from "next/link";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { FolderOpen, Trash2 } from "lucide-react";
import { ActionMenu } from "@/components/common/ActionMenu";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { Reveal } from "@/components/common/Reveal";
import { Button } from "@/components/ui/button";
import { projectRoute } from "@/lib/constants/routes";
import type { ProjectCardProps } from "../types";
import { useProjectPreview } from "../hooks/useProjectPreview";
import { ProjectThumbnail } from "./ProjectThumbnail";
import styles from "../dashboard.module.css";

export type { ProjectCardProps } from "../types";
export { formatDateTime } from "../utils";

export function ProjectCard({ project, onDelete }: ProjectCardProps) {
  const t = useTranslations("projects");
  const thumbnail = useProjectPreview(project);
  const artifactCount = thumbnail.preview?.artifactCount;
  const [confirm, setConfirm] = useState(false);
  return <Reveal><article className={styles.projectCard}>
    <ProjectThumbnail project={project} state={thumbnail} />
    <div className={styles.cardMenu}><ActionMenu label={t("dashboard.projectActions", { name: project.name })}>
      <Button asChild variant="ghost" className="justify-start"><Link href={projectRoute(project.id)}><FolderOpen />{t("dashboard.openWorkspace")}</Link></Button>
      <Button variant="ghost" className="justify-start text-destructive" onClick={() => setConfirm(true)}><Trash2 />{t("delete")}</Button>
    </ActionMenu></div>
    <div className={styles.cardMeta}><h2 title={project.name}><Link href={projectRoute(project.id)}>{project.name}</Link></h2>
      <p>{artifactCount !== undefined && t("artifactCount", { count: artifactCount })}</p>
    </div>
    <div className={styles.cardActions}>
      <Button asChild size="sm"><Link href={projectRoute(project.id)}><FolderOpen aria-hidden="true" />{t("dashboard.openWorkspace")}</Link></Button>
    </div>
    <ConfirmDialog open={confirm} onOpenChange={setConfirm} title={t("dashboard.deleteTitle")} description={t("deleteConfirm", { name: project.name })}
      confirmLabel={t("delete")} cancelLabel={t("cancel")} pendingLabel={t("deleting")} errorMessage={t("dashboard.deleteFailed")} onConfirm={() => onDelete(project.id)} />
  </article></Reveal>;
}
