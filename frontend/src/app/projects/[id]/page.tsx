import { notFound } from "next/navigation";
import { ProjectWorkspace } from "@/features/artifacts/ProjectWorkspace";
import { UUID_PATTERN } from "@/features/artifacts/types";

export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!UUID_PATTERN.test(id)) notFound();
  return <ProjectWorkspace key={id.toLowerCase()} projectId={id.toLowerCase()} />;
}
