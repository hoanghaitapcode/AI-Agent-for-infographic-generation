import { FolderPlus, SearchX } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { PROJECT_SKELETONS } from "../constants";
import styles from "../dashboard.module.css";

export function ProjectGridSkeleton() {
  const t = useTranslations("projects");
  return <div className={styles.projectGrid} role="status" aria-label={t("loading")}>
    <span className="sr-only">{t("loading")}</span>{PROJECT_SKELETONS.map(key => <div key={key} aria-hidden="true" className={`${styles.projectCard} motion-safe:animate-pulse`}>
      <div className={styles.thumbnail} /><div className={styles.cardMeta}><div className="h-4 max-w-64 rounded bg-muted" /><div className="mt-2 h-3 max-w-36 rounded bg-muted" /></div>
    </div>)}
  </div>;
}

export function ProjectEmptyState({ filtered, onCreate }: { filtered: boolean; onCreate: () => void }) {
  const t = useTranslations("projects");
  const Icon = filtered ? SearchX : FolderPlus;
  return <div className={styles.emptyState}>
    <span className="mb-3 flex size-10 items-center justify-center rounded-md bg-secondary text-foreground"><Icon size={21} strokeWidth={1.5} aria-hidden="true" /></span>
    <h2 className="text-lg font-semibold">{t(filtered ? "dashboard.noMatches" : "noProjects")}</h2>
    <p className="mt-2 max-w-md text-sm leading-7 text-muted-foreground">{t(filtered ? "dashboard.noMatchesHelp" : "noProjectsDesc")}</p>
    {!filtered && <Button className="mt-6" onClick={onCreate}>{t("createNew")}</Button>}
  </div>;
}
