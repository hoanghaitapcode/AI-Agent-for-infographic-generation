"use client";

import Link from "next/link";
import { useState } from "react";
import { useTranslations } from "next-intl";
import type { Project } from "../types";

export interface ProjectCardProps {
  project: Project;
  onDelete: (id: string) => Promise<void>;
}

export function formatDateTime(isoString: string): string {
  try {
    const date = new Date(isoString);
    if (isNaN(date.getTime())) return isoString;
    return new Intl.DateTimeFormat("vi-VN", {
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    }).format(date);
  } catch {
    return isoString;
  }
}

export function ProjectCard({ project, onDelete }: ProjectCardProps) {
  const t = useTranslations();
  const [isDeleting, setIsDeleting] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const handleDelete = async () => {
    setIsDeleting(true);
    try {
      await onDelete(project.id);
    } catch {
      setIsDeleting(false);
      setConfirmDelete(false);
    }
  };

  return (
    <div className="flex flex-col justify-between rounded-xl border border-border bg-card p-5 shadow-sm transition-all hover:border-primary/50 hover:shadow-md">
      <div>
        <div className="flex items-start justify-between gap-2">
          <h3 className="font-semibold text-lg text-foreground line-clamp-2" title={project.name}>
            {project.name}
          </h3>
          <span className="text-xl">📊</span>
        </div>
        <p className="mt-2 text-xs text-muted-foreground">
          {t("projects.updatedAt", { date: formatDateTime(project.updatedAt) })}
        </p>
      </div>

      <div className="mt-6 pt-4 border-t border-border flex items-center justify-between gap-3">
        <Link
          href={`/projects/${project.id}/edit`}
          className="inline-flex items-center justify-center rounded-lg bg-primary px-4 py-2 text-sm font-medium text-primary-foreground hover:bg-primary/90 transition-colors shadow-sm"
        >
          {t("projects.edit")}
        </Link>

        {confirmDelete ? (
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              disabled={isDeleting}
              onClick={handleDelete}
              className="rounded-lg bg-destructive px-3 py-1.5 text-xs font-medium text-destructive-foreground hover:bg-destructive/90 transition-colors disabled:opacity-50"
            >
              {isDeleting ? t("projects.deleting") : t("projects.delete")}
            </button>
            <button
              type="button"
              disabled={isDeleting}
              onClick={() => setConfirmDelete(false)}
              className="rounded-lg border border-input px-2.5 py-1.5 text-xs text-muted-foreground hover:bg-accent transition-colors"
            >
              {t("projects.cancel")}
            </button>
          </div>
        ) : (
          <button
            type="button"
            onClick={() => setConfirmDelete(true)}
            className="rounded-lg border border-transparent px-3 py-1.5 text-xs text-muted-foreground hover:border-destructive/30 hover:bg-destructive/10 hover:text-destructive transition-colors"
          >
            {t("projects.delete")}
          </button>
        )}
      </div>
    </div>
  );
}
