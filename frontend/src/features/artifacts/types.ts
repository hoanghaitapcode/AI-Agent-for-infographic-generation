import type { DocumentSpec } from "@/features/editor/types";

import type { LayoutSelection } from "@/features/images/api";

export interface Artifact extends LayoutSelection {
  id: string;
  projectId: string;
  name: string;
  prompt: string;
  revision: number;
  updatedAt: string;
  createdAt: string;
  previewAssetId?: string;
}

export interface ArtifactListResponse { items: Artifact[] }
export interface ArtifactResponse { artifact: Artifact }
export interface CreateArtifactResponse extends ArtifactResponse { document: DocumentSpec }
export interface UpdateArtifactInput extends LayoutSelection { name?: string; prompt?: string }
export type WorkspaceMode = "generate" | "analysis" | "layers";

export const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function artifactRoute(projectId: string, artifactId: string, mode: WorkspaceMode = "generate") {
  return `/projects/${encodeURIComponent(projectId)}/artifacts/${encodeURIComponent(artifactId)}${mode === "generate" ? "" : `?mode=${mode}`}`;
}
