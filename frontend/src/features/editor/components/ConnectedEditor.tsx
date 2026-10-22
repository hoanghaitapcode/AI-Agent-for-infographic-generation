"use client";

import { EditorHost } from "./EditorHost";
import { EditorSidebar } from "./EditorSidebar";
import { useMemo } from "react";
import { createArtifactFetch } from "@/lib/api/artifact-fetch";
import { createDocumentAPI } from "../api/documents";
import { createEditAPI } from "../api/edits";
import { createImageAPI } from "@/features/images/api";
import { createVersionAPI } from "@/features/data-versions/api";
import type { NavigationState } from "@/types/navigation";

export function ConnectedEditor({ projectId, artifactId, embedded, onNavigationStateChange }: {
  projectId: string; artifactId?: string; embedded?: boolean; onNavigationStateChange?: (state: NavigationState) => void;
}) {
  const clients = useMemo(() => {
    if (!artifactId) return undefined;
    const request = createArtifactFetch(projectId, artifactId);
    return { document: createDocumentAPI(request), edit: createEditAPI(request), image: createImageAPI(request), version: createVersionAPI(request) };
  }, [projectId, artifactId]);
  return (
    <EditorHost
      key={artifactId ?? projectId}
      projectId={projectId}
      api={clients?.document}
      restoreAdapter={clients?.version}
      embedded={embedded}
      onNavigationStateChange={onNavigationStateChange}
      renderTools={(persistence, targetId) => (
        <EditorSidebar
          key={projectId}
          projectId={projectId}
          targetId={targetId}
          persistence={persistence}
          clients={clients}
          artifactId={artifactId}
        />
      )}
    />
  );
}

