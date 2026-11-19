import { Suspense, type ReactNode } from "react";
import { notFound } from "next/navigation";
import { ProjectWorkspaceRoute } from "@/features/artifacts/ProjectWorkspaceRoute";
import { UUID_PATTERN } from "@/features/artifacts/types";

export default async function WorkspaceLayout({ params, children }: {
  params: Promise<{ id: string }>; children: ReactNode;
}) {
  const { id } = await params;
  if (!UUID_PATTERN.test(id)) notFound();
  return <>
    {children}
    <Suspense><ProjectWorkspaceRoute projectId={id.toLowerCase()} /></Suspense>
  </>;
}
