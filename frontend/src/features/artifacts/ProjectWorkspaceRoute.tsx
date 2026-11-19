"use client";

import { useParams, useSearchParams } from "next/navigation";
import type { ReactNode } from "react";
import { ProjectWorkspace } from "./ProjectWorkspace";

export function ProjectWorkspaceRoute({ projectId, children }: { projectId: string; children: ReactNode }) {
  const params = useParams<{ artifactId?: string }>();
  const mode = useSearchParams().get("mode");
  return <>{children}<ProjectWorkspace key={projectId} projectId={projectId} artifactId={params.artifactId?.toLowerCase()}
    mode={mode === "edit" || mode === "analysis" ? mode : "generate"} /></>;
}
