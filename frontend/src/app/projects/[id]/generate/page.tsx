import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";
import { ProtectedWorkspace } from "@/features/auth/components/ProtectedWorkspace";
import { GenerationPage } from "@/features/generation/GenerationPage";
import { generationRoute } from "@/lib/constants/routes";

export async function generateMetadata() {
  const t = await getTranslations("generation");
  return { title: `${t("entry")} | InfoCraft` };
}

export default async function Page({ params, searchParams }: {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ target?: string | string[] }>;
}) {
  const { id } = await params;
  if (!/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(id)) notFound();
  const { target } = await searchParams;
  const projectId = id.toLowerCase();
  const initialTargetId = typeof target === "string" ? target : undefined;
  const returnPath = `${generationRoute(projectId)}${initialTargetId ? `?target=${encodeURIComponent(initialTargetId)}` : ""}`;
  return <ProtectedWorkspace returnPath={returnPath}>
    <GenerationPage key={projectId} projectId={projectId} initialTargetId={initialTargetId} />
  </ProtectedWorkspace>;
}
