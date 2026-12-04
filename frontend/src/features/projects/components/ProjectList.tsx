"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import { LayoutTemplate, LoaderCircle, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ROUTES } from "@/lib/constants/routes";
import { useProjects } from "../hooks/useProjects";
import type { ProjectFilter, ProjectSort } from "../types";
import { selectProjects } from "../utils";
import { ProjectCard } from "./ProjectCard";
import { ProjectFilters } from "./ProjectFilters";
import { ProjectEmptyState, ProjectGridSkeleton } from "./ProjectListStates";
import { CreateProjectModal } from "./CreateProjectModal";
import styles from "../dashboard.module.css";

export function ProjectList({ query = "", onClearQuery }: { query?: string; onClearQuery?: () => void }) {
  const t = useTranslations("projects");
  const locale = useLocale();
  const data = useProjects();
  const [creating, setCreating] = useState(false);
  const [filter, setFilter] = useState<ProjectFilter>("all");
  const [sort, setSort] = useState<ProjectSort>("updated");
  const visible = useMemo(() => selectProjects(data.projects, query, filter, sort, locale), [data.projects, query, filter, sort, locale]);
  return <section aria-label={t("workspace")} aria-busy={data.loading || data.loadingMore}>
    <div className={styles.projectToolbar}>
      <Button onClick={() => setCreating(true)}><Plus />{t("createNew")}</Button>
      <Button asChild variant="outline"><Link href={ROUTES.templates}><LayoutTemplate />{t("dashboard.exploreTemplates")}</Link></Button>
    </div>
    <ProjectFilters filter={filter} sort={sort} onFilter={setFilter} onSort={setSort} />
    {!data.loading && !data.error && <p role="status" className={styles.resultCount}>{t("dashboard.results", { shown: visible.length, loaded: data.projects.length })}</p>}
    {data.loading ? <ProjectGridSkeleton /> : data.error ? <div className={styles.emptyState}>
      <p role="alert" className="text-sm text-destructive">{t("fetchError")}</p><Button variant="outline" className="mt-4" onClick={data.refresh}>{t("retry")}</Button>
    </div> : <>
      {visible.length ? <div className={styles.projectGrid}>{visible.map(project => <ProjectCard key={project.id} project={project} onDelete={data.remove} />)}</div>
        : <ProjectEmptyState
          filtered={Boolean(query.trim()) || filter !== "all" || data.projects.length > 0}
          onCreate={() => setCreating(true)}
          onClearFilters={(query.trim() && onClearQuery) || filter !== "all" ? () => {
            onClearQuery?.(); setFilter("all");
          } : undefined}
        />}
      {data.hasMore && <div className="mt-7 flex flex-col items-center gap-3 text-center">
        {(query.trim() || filter !== "all" || sort === "name") && <p className="max-w-md text-xs leading-6 text-muted-foreground">{t("dashboard.searchScope")}</p>}
        {data.moreError && <p role="alert" className="text-sm text-destructive">{t("fetchError")}</p>}
        <Button variant="outline" disabled={data.loadingMore} onClick={() => void data.loadMore()}>
          {data.loadingMore && <LoaderCircle className="animate-spin motion-reduce:animate-none" />}{data.loadingMore ? t("loading") : data.moreError ? t("retry") : t("loadMore")}
        </Button>
      </div>}
    </>}
    <CreateProjectModal isOpen={creating} onClose={() => setCreating(false)} />
  </section>;
}
