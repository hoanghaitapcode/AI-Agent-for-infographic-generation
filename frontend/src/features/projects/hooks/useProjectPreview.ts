import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { SessionReadCache } from "@/lib/api/session-read-cache";
import { sessionIdentity } from "@/features/auth/session-identity";
import { getProjectPreview } from "../api";
import { THUMBNAIL_ROOT_MARGIN } from "../constants";
import type { Project, ProjectPreview } from "../types";

const previews = new SessionReadCache<ProjectPreview>(60_000);

export function useProjectPreview(project: Project) {
  const { epoch } = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const [visible, setVisible] = useState(false);
  const [preview, setPreview] = useState<ProjectPreview | null>(null);
  const [failed, setFailed] = useState(false);
  const [retry, setRetry] = useState(0);
  const ref = useCallback((node: HTMLDivElement | null) => {
    if (!node) return;
    if (!("IntersectionObserver" in window)) { setVisible(true); return; }
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) { setVisible(true); observer.disconnect(); }
    }, { rootMargin: THUMBNAIL_ROOT_MARGIN });
    observer.observe(node);
    return () => observer.disconnect();
  }, []);
  const [previewScope, setPreviewScope] = useState({ project, visible, retry, epoch });
  if (previewScope.project !== project || previewScope.visible !== visible || previewScope.retry !== retry || previewScope.epoch !== epoch) {
    setPreviewScope({ project, visible, retry, epoch });
    setFailed(false); setPreview(null);
  }
  useEffect(() => {
    if (!visible) return;
    let active = true;
    // Job completion need not change the project's updatedAt. Each fresh list
    // response gets fresh previews, while filters reuse the same project objects.
    previews.read(project, signal => getProjectPreview(project.id, signal)).then(value => {
      if (active) setPreview(value);
    }).catch(() => {
      if (active) setFailed(true);
    });
    return () => { active = false; };
  }, [project, visible, retry, epoch]);
  return { ref, preview, failed, onImageError: () => setFailed(true),
    retry: () => { previews.delete(project); setRetry(value => value + 1); } };
}
