import { notFound } from "next/navigation";
import { ProjectWorkspace } from "@/features/artifacts/ProjectWorkspace";
import { UUID_PATTERN } from "@/features/artifacts/types";

export default async function Page({ params, searchParams }: {
  params: Promise<{ id: string; artifactId: string }>;
  searchParams: Promise<{ mode?: string | string[] }>;
}) {
  const { id, artifactId } = await params;
  if (!UUID_PATTERN.test(id) || !UUID_PATTERN.test(artifactId)) notFound();
  const { mode } = await searchParams;
  const projectId = id.toLowerCase();
  const selectedId = artifactId.toLowerCase();
  return <ProjectWorkspace key={`${projectId}:${selectedId}`} projectId={projectId} artifactId={selectedId} mode={mode === "edit" || mode === "analysis" ? mode : "generate"} />;
}
