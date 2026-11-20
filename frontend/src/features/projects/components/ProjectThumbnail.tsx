import Image from "next/image";
import Link from "next/link";
import { FileImage, ImageOff, LoaderCircle } from "lucide-react";
import { useTranslations } from "next-intl";
import { DocumentPreview } from "@/components/common/DocumentPreview";
import { Button } from "@/components/ui/button";
import { projectRoute } from "@/lib/constants/routes";
import type { Project } from "../types";
import type { useProjectPreview } from "../hooks/useProjectPreview";
import styles from "../dashboard.module.css";

export function ProjectThumbnail({ project, state }: { project: Project; state: ReturnType<typeof useProjectPreview> }) {
  const t = useTranslations("projects.dashboard");
  const { ref, preview, failed, onImageError, retry } = state;
  return <div ref={ref} className={styles.thumbnail}>
    {failed ? <div className="flex flex-col items-center gap-2 px-4 text-center text-muted-foreground"><ImageOff size={24} aria-hidden="true" /><span className="text-xs">{t("previewError")}</span><Button variant="ghost" size="sm" onClick={retry} className="h-8 text-xs">{t("retryPreview")}</Button></div>
      : preview ? <Link href={projectRoute(project.id)} className={styles.thumbnailLink} aria-label={t("openProject", { name: project.name })}>
        {preview.kind === "image" ? (
          <Image
            src={`/api/v1/assets/${encodeURIComponent(preview.assetId)}`}
            alt=""
            width={320}
            height={240}
            unoptimized
            className="h-full w-full object-contain"
            onError={onImageError}
          />
        ) : preview.kind === "document" ? (
          <DocumentPreview spec={preview.spec} label={project.name} />
        ) : (
          <div className="flex flex-col items-center gap-3 text-muted-foreground"><FileImage size={32} strokeWidth={1.3} /><span className="text-xs">{t("emptyDocument")}</span></div>
        )}
      </Link> : <span role="status" className="flex items-center gap-2 text-xs text-muted-foreground"><LoaderCircle className="size-4 animate-spin motion-reduce:animate-none" />{t("loadingPreview")}</span>}
  </div>;
}
