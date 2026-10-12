"use client";

import { useEffect, useState, useCallback } from "react";
import { useTranslations } from "next-intl";
import type { Project } from "../types";
import { listProjects, deleteProject } from "../api";
import { ProjectCard } from "./ProjectCard";
import { CreateProjectModal } from "./CreateProjectModal";

const PAGE_SIZE = 12;

export function ProjectList() {
  const t = useTranslations();
  const [projects, setProjects] = useState<Project[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [offset, setOffset] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [refreshTrigger, setRefreshTrigger] = useState(0);

  useEffect(() => {
    let ignore = false;

    listProjects({ limit: PAGE_SIZE, offset: 0 })
      .then((res) => {
        if (!ignore) {
          setProjects(res.items);
          setOffset(res.items.length);
          setHasMore(res.items.length === PAGE_SIZE);
          setError(null);
        }
      })
      .catch(() => {
        if (!ignore) {
          setError(t("projects.fetchError"));
        }
      })
      .finally(() => {
        if (!ignore) {
          setIsLoading(false);
        }
      });

    return () => {
      ignore = true;
    };
  }, [refreshTrigger, t]);

  const loadMore = useCallback(async () => {
    setIsLoadingMore(true);
    try {
      const res = await listProjects({ limit: PAGE_SIZE, offset });
      setProjects((prev) => [...prev, ...res.items]);
      setOffset((prev) => prev + res.items.length);
      setHasMore(res.items.length === PAGE_SIZE);
    } catch {
      setError(t("projects.fetchError"));
    } finally {
      setIsLoadingMore(false);
    }
  }, [offset, t]);

  const handleDelete = async (id: string) => {
    await deleteProject(id);
    setProjects((prev) => prev.filter((p) => p.id !== id));
  };

  const handleRefresh = () => {
    setIsLoading(true);
    setRefreshTrigger((prev) => prev + 1);
  };

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h2 className="text-xl font-bold text-foreground">{t("projects.workspace")}</h2>
          <p className="text-sm text-muted-foreground">
            {projects.length > 0
              ? `${projects.length} infographic đang lưu trữ`
              : t("projects.noProjectsDesc")}
          </p>
        </div>

        <button
          type="button"
          onClick={() => setIsModalOpen(true)}
          className="inline-flex items-center gap-2 rounded-xl bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground shadow-sm hover:bg-primary/90 transition-all hover:shadow"
        >
          <span>＋</span>
          <span>{t("projects.createNew")}</span>
        </button>
      </div>

      {isLoading ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-5">
          {[1, 2, 3].map((i) => (
            <div
              key={i}
              className="h-44 rounded-xl border border-border bg-card/60 p-5 animate-pulse space-y-4"
            >
              <div className="h-6 w-3/4 rounded bg-muted"></div>
              <div className="h-4 w-1/2 rounded bg-muted"></div>
              <div className="mt-8 h-8 w-1/3 rounded bg-muted"></div>
            </div>
          ))}
        </div>
      ) : error ? (
        <div className="rounded-xl border border-destructive/20 bg-destructive/10 p-6 text-center">
          <p className="text-sm text-destructive">{error}</p>
          <button
            type="button"
            onClick={handleRefresh}
            className="mt-3 rounded-lg bg-primary px-4 py-2 text-xs font-medium text-primary-foreground"
          >
            {t("projects.retry")}
          </button>
        </div>
      ) : projects.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-border bg-card/50 p-12 text-center">
          <div className="text-5xl mb-3">🎨</div>
          <h3 className="text-lg font-semibold text-foreground">{t("projects.noProjects")}</h3>
          <p className="mt-1 text-sm text-muted-foreground max-w-md mx-auto">
            {t("projects.noProjectsDesc")}
          </p>
          <button
            type="button"
            onClick={() => setIsModalOpen(true)}
            className="mt-6 inline-flex items-center gap-2 rounded-xl bg-primary px-5 py-2.5 text-sm font-semibold text-primary-foreground shadow-sm hover:bg-primary/90 transition-all"
          >
            <span>＋</span>
            <span>{t("projects.createNew")}</span>
          </button>
        </div>
      ) : (
        <>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-5">
            {projects.map((project) => (
              <ProjectCard key={project.id} project={project} onDelete={handleDelete} />
            ))}
          </div>

          {hasMore && (
            <div className="text-center pt-4">
              <button
                type="button"
                disabled={isLoadingMore}
                onClick={loadMore}
                className="rounded-xl border border-input bg-card px-6 py-2.5 text-sm font-medium text-foreground hover:bg-accent transition-colors disabled:opacity-50"
              >
                {isLoadingMore ? t("projects.loading") : t("projects.loadMore")}
              </button>
            </div>
          )}
        </>
      )}

      <CreateProjectModal
        isOpen={isModalOpen}
        onClose={() => setIsModalOpen(false)}
        onCreated={handleRefresh}
      />
    </div>
  );
}
