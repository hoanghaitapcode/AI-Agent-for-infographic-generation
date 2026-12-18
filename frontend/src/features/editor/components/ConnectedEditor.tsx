"use client";

import { EditorHost } from "./EditorHost";
import { IllustrationSync } from "./IllustrationSync";
import { EditorSidebar } from "./EditorSidebar";
import { useMemo } from "react";
import { createArtifactFetch } from "@/lib/api/artifact-fetch";
import { createDocumentAPI } from "../api/documents";
import { createEditAPI } from "../api/edits";
import { createImageAPI, imageAPI } from "@/features/images/api";
import { createVersionAPI } from "@/features/data-versions/api";
import type { NavigationState } from "@/types/navigation";
import { useEditorIdentity } from "@/features/auth/hooks/useEditorIdentity";
import { useTranslations } from "next-intl";

export function ConnectedEditor({ projectId, artifactId, embedded, onNavigationStateChange }: {
  projectId: string; artifactId?: string; embedded?: boolean; onNavigationStateChange?: (state: NavigationState) => void;
}) {
  const session = useEditorIdentity();
  const t = useTranslations();
  const clients = useMemo(() => {
    if (!artifactId) return undefined;
    const request = createArtifactFetch(projectId, artifactId);
    return { document: createDocumentAPI(request), edit: createEditAPI(request), image: { ...createImageAPI(request), getCapabilities: imageAPI.getCapabilities }, version: createVersionAPI(request) };
  }, [projectId, artifactId]);
  if (!session.ownerId) return <section className="space-y-3 p-6">
    <p role={session.failed || session.identity.known ? "alert" : "status"}>{t(session.failed ? "projects.checkError" : session.identity.known ? "editor.relogin" : "projects.checking")}</p>
    {(session.failed || session.identity.known) && <button type="button" onClick={session.retry} className="rounded border p-2">{t("projects.retry")}</button>}
  </section>;
  return (
    <EditorHost
      key={`${session.ownerId}:${artifactId ?? projectId}`}
      projectId={projectId}
      api={clients?.document}
      restoreAdapter={clients?.version}
      sessionRequired={session.identity.known && !session.identity.userId}
      embedded={embedded}
      onNavigationStateChange={onNavigationStateChange}
      renderStatus={({ draft, store, readOnly }) => artifactId && session.identity.userId && !readOnly &&
        draft?.documentId === artifactId && draft.elements.some(layer =>
          layer.id === "mcp-illustration" && layer.kind === "image" && !layer.assetId && !layer.locks.content
        ) && <IllustrationSync key={session.identity.epoch} epoch={session.identity.epoch}
          projectId={projectId} artifactId={artifactId} store={store} />}
      renderTools={(persistence, targetId) => (
        <EditorSidebar
          key={projectId}
          projectId={projectId}
          targetId={targetId}
          persistence={persistence}
          clients={clients}
          artifactId={artifactId}
          userId={session.identity.userId ?? ""}
          sessionEpoch={session.identity.epoch}
        />
      )}
    />
  );
}

