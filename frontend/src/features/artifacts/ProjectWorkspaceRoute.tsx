"use client";

import { useParams, useSearchParams } from "next/navigation";
import { ProtectedWorkspace } from "@/features/auth/components/ProtectedWorkspace";
import { ProjectWorkspace } from "./ProjectWorkspace";
import { artifactRoute, UUID_PATTERN } from "./types";

export function ProjectWorkspaceRoute({ projectId }: { projectId: string }) {
  const { artifactId } = useParams<{ artifactId?: string }>();
  const modes = useSearchParams().getAll("mode");
  const requestedMode = modes.length === 1 ? modes[0] : undefined;
  const mode = requestedMode === "analysis" || requestedMode === "layers" ? requestedMode : "generate";
  if (artifactId && !UUID_PATTERN.test(artifactId)) return null;

  const normalizedId = artifactId?.toLowerCase();
  return <ProtectedWorkspace returnPath={normalizedId ? artifactRoute(projectId, normalizedId, mode) : `/projects/${encodeURIComponent(projectId)}`}>
    <ProjectWorkspace key={projectId} projectId={projectId} artifactId={normalizedId} mode={mode} />
  </ProtectedWorkspace>;
}
