import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { listArtifacts } from "@/features/artifacts/api";
import { documentAPI } from "@/features/editor/api/documents";
import type { DocumentSpec } from "@/features/editor/types";
import { SessionReadCache } from "@/lib/api/session-read-cache";
import { sessionIdentity } from "@/features/auth/session-identity";
import { THUMBNAIL_ROOT_MARGIN } from "../constants";
import type { Project } from "../types";

type ProjectPreview = { artifactCount: number } & (
  | { kind: "image"; assetId: string }
  | { kind: "document"; spec: DocumentSpec }
  | { kind: "empty" }
  | { kind: "unavailable" }
);

const previews = new SessionReadCache<ProjectPreview>(60_000);

async function loadProjectPreview(projectId: string, signal: AbortSignal): Promise<ProjectPreview> {
  const { items } = await listArtifacts(projectId, signal);
  const artifactCount = items.length;
  if (artifactCount === 0) return { kind: "empty", artifactCount };

  // The API orders artifacts by most recently updated.
  const assetId = items.find(artifact => artifact.previewAssetId)?.previewAssetId;
  if (assetId) return { kind: "image", assetId, artifactCount };

  try {
    const spec = await documentAPI.load(projectId, signal);
    const hasContent = spec.elements.some(element => element.kind !== "image" || element.assetId);
    return hasContent ? { kind: "document", spec, artifactCount } : { kind: "empty", artifactCount };
  } catch {
    signal.throwIfAborted();
    return { kind: "unavailable", artifactCount };
  }
}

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
    // A fresh dashboard list gets fresh counts, while local filters reuse each project object.
    previews.read(project, signal => loadProjectPreview(project.id, signal)).then(value => {
      if (active) setPreview(value);
    }).catch(() => {
      if (active) setFailed(true);
    });
    return () => { active = false; };
  }, [project, visible, retry, epoch]);
  return {
    ref,
    preview,
    failed: failed || preview?.kind === "unavailable",
    onImageError: () => setFailed(true),
    retry: () => { previews.delete(project); setRetry(value => value + 1); },
  };
}
