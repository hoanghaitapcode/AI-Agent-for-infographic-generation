import { Suspense, type ReactNode } from "react";
import { notFound } from "next/navigation";
import { UUID_PATTERN } from "@/features/artifacts/types";
import { ProjectWorkspaceRoute } from "@/features/artifacts/ProjectWorkspaceRoute";

export default async function WorkspaceLayout({ params, children }: {
  params: Promise<{ id: string }>; children: ReactNode;
}) {
  const { id } = await params;
  if (!UUID_PATTERN.test(id)) notFound();
  return <Suspense><ProjectWorkspaceRoute projectId={id.toLowerCase()}>{children}</ProjectWorkspaceRoute></Suspense>;
}
