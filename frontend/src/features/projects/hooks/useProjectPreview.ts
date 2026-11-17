import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { documentAPI } from "@/features/editor/api/documents";
import type { DocumentSpec } from "@/features/editor/types";
import { SessionReadCache } from "@/lib/api/session-read-cache";
import { sessionIdentity } from "@/features/auth/session-identity";
import { THUMBNAIL_ROOT_MARGIN } from "../constants";

const previews = new SessionReadCache<DocumentSpec>(60_000);

export function useProjectPreview(projectId: string, updatedAt: string) {
  const { epoch } = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const cacheKey = JSON.stringify([projectId, updatedAt]);
  const [visible, setVisible] = useState(false);
  const [spec, setSpec] = useState<DocumentSpec | null>(null);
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
  const [previewScope, setPreviewScope] = useState({ projectId, updatedAt, visible, retry, epoch });
  if (previewScope.projectId !== projectId || previewScope.updatedAt !== updatedAt || previewScope.visible !== visible || previewScope.retry !== retry || previewScope.epoch !== epoch) {
    setPreviewScope({ projectId, updatedAt, visible, retry, epoch });
    setFailed(false); setSpec(null);
  }
  useEffect(() => {
    if (!visible) return;
    let active = true;
    previews.read(cacheKey, signal => documentAPI.load(projectId, signal)).then(value => {
      if (active) setSpec(value);
    }).catch(() => {
      if (active) setFailed(true);
    });
    return () => { active = false; };
  }, [projectId, cacheKey, visible, retry, epoch]);
  return { ref, spec, failed, retry: () => { previews.delete(cacheKey); setRetry(value => value + 1); } };
}
