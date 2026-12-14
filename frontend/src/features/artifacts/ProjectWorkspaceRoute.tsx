"use client";

import { useParams, useSearchParams } from "next/navigation";
import { ProjectWorkspace } from "./ProjectWorkspace";
import { UUID_PATTERN } from "./types";

export function ProjectWorkspaceRoute({ projectId }: { projectId: string }) {
  const { artifactId } = useParams<{ artifactId?: string }>();
  const modes = useSearchParams().getAll("mode");
  const mode = modes.length === 1 ? modes[0] : undefined;
  if (artifactId && !UUID_PATTERN.test(artifactId)) return null;

  return <ProjectWorkspace key={projectId} projectId={projectId} artifactId={artifactId?.toLowerCase()}
    mode={mode === "analysis" || mode === "layers" ? mode : "generate"} />;
}
