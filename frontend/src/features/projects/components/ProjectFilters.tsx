import { ArrowDownWideNarrow } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { PROJECT_FILTERS, PROJECT_SORTS } from "../constants";
import type { ProjectFilter, ProjectSort } from "../types";
import styles from "../dashboard.module.css";

export function ProjectFilters({ filter, sort, onFilter, onSort }: { filter: ProjectFilter; sort: ProjectSort; onFilter: (filter: ProjectFilter) => void; onSort: (sort: ProjectSort) => void }) {
  const t = useTranslations("projects.dashboard");
  return <div className={styles.filters}>
    <div role="group" aria-label={t("filterLabel")} className="flex flex-wrap gap-1">{PROJECT_FILTERS.map(value => <Button key={value} variant={filter === value ? "secondary" : "ghost"} size="sm" onClick={() => onFilter(value)} aria-pressed={filter === value}>{t(`filters.${value}`)}</Button>)}</div>
    <label className={styles.sort}><ArrowDownWideNarrow size={15} aria-hidden="true" /><span className="sr-only">{t("sortLabel")}</span>
      <select value={sort} onChange={event => onSort(event.target.value as ProjectSort)}>{PROJECT_SORTS.map(value => <option key={value} value={value}>{t(`sort.${value}`)}</option>)}</select>
    </label>
  </div>;
}
