import { FolderPlus, SearchX } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { PROJECT_SKELETONS } from "../constants";
import styles from "../dashboard.module.css";

export function ProjectGridSkeleton() {
  const t = useTranslations("projects");
  return <div className={styles.projectGrid} role="status" aria-label={t("loading")}>
    <span className="sr-only">{t("loading")}</span>{PROJECT_SKELETONS.map(key => <div key={key} aria-hidden="true" className="rounded-2xl border border-border bg-card p-3 motion-safe:animate-pulse">
      <div className="h-44 rounded-xl bg-muted" /><div className="mt-4 h-4 w-4/5 rounded bg-muted" /><div className="mb-2 mt-3 h-3 w-1/2 rounded bg-muted" />
    </div>)}
  </div>;
}

export function ProjectEmptyState({ filtered, onCreate, onClearFilters }: { filtered: boolean; onCreate: () => void; onClearFilters?: () => void }) {
  const t = useTranslations("projects");
  const locale = useLocale();
  const Icon = filtered ? SearchX : FolderPlus;
  return <div className={styles.emptyState}>
    <Icon aria-hidden="true" className="mb-3 text-muted-foreground" size={26} strokeWidth={1.5} />
    <h2 className="text-lg font-semibold">{t(filtered ? "dashboard.noMatches" : "noProjects")}</h2>
    <p className="mt-2 max-w-md text-sm leading-7 text-muted-foreground">{t(filtered ? "dashboard.noMatchesHelp" : "noProjectsDesc")}</p>
    {!filtered && <Button className="mt-5" onClick={onCreate}>{t("createNew")}</Button>}
    {onClearFilters && <Button className="mt-5" variant="outline" onClick={onClearFilters}>
      {locale === "vi" ? "Xóa tìm kiếm và bộ lọc" : "Clear search and filters"}
    </Button>}
  </div>;
}
