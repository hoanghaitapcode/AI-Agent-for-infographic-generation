import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { listArtifacts } from "@/features/artifacts/api";
import { listImageVersions } from "@/features/images/api";
import { createDocumentAPI, DocumentAPIError, documentAPI } from "@/features/editor/api/documents";
import type { DocumentSpec } from "@/features/editor/types";
import { createArtifactFetch } from "@/lib/api/artifact-fetch";
import { APIError } from "@/lib/api/client";
import { SessionReadCache } from "@/lib/api/session-read-cache";
import { sessionIdentity } from "@/features/auth/session-identity";
import { THUMBNAIL_ROOT_MARGIN } from "../constants";
import type { Project } from "../types";

type ProjectPreview = { kind: "image"; assetId: string } | { kind: "document"; spec: DocumentSpec } | { kind: "empty" };

const previews = new SessionReadCache<ProjectPreview>(60_000);

function documentPreview(spec: DocumentSpec): ProjectPreview {
  const hasContent = spec.elements.some(element => element.kind === "image" ? Boolean(element.assetId)
    : element.kind === "text" ? Boolean(element.text.trim()) : true);
  return hasContent ? { kind: "document", spec } : { kind: "empty" };
}

async function loadProjectPreview(projectId: string, signal: AbortSignal): Promise<ProjectPreview> {
  const { items } = await listArtifacts(projectId, signal);
  // Artifacts are sorted newest first, including designs with only empty frames.
  const assetId = items.find(artifact => artifact.previewAssetId)?.previewAssetId;
  if (assetId) return { kind: "image", assetId };

  for (const artifact of items) {
    const api = createDocumentAPI(createArtifactFetch(projectId, artifact.id));
    try {
      const preview = documentPreview(await api.load(projectId, signal));
      if (preview.kind !== "empty") return preview;
    } catch (error) {
      // An artifact can be deleted after reading the list.
      if (!(error instanceof DocumentAPIError && error.status === 404)) throw error;
    }
  }

  // Studio records completed results even if the image frame was never filled.
  for (const artifact of items) {
    try {
      const { items: versions } = await listImageVersions(projectId, artifact.id, null, signal, 1);
      if (versions[0]?.assetId) return { kind: "image", assetId: versions[0].assetId };
    } catch (error) {
      if (!(error instanceof APIError && error.status === 404)) throw error;
    }
  }

  try {
    return documentPreview(await documentAPI.load(projectId, signal));
  } catch (error) {
    if (error instanceof DocumentAPIError && error.status === 404) return { kind: "empty" };
    throw error;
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
    // Job completion need not change the project's updatedAt. Each fresh list
    // response gets fresh previews, while filters reuse the same project objects.
    previews.read(project, signal => loadProjectPreview(project.id, signal)).then(value => {
      if (active) setPreview(value);
    }).catch(() => {
      if (active) setFailed(true);
    });
    return () => { active = false; };
  }, [project, visible, retry, epoch]);
  return { ref, preview, failed, onImageError: () => setFailed(true),
    retry: () => { previews.delete(project); setRetry(value => value + 1); } };
}
