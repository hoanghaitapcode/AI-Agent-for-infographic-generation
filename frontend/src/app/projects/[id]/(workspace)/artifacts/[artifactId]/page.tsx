import { notFound, redirect } from "next/navigation";
import { artifactRoute, UUID_PATTERN } from "@/features/artifacts/types";

export default async function Page({ params, searchParams }: {
  params: Promise<{ id: string; artifactId: string }>;
  searchParams: Promise<{ mode?: string | string[] }>;
}) {
  const { id, artifactId } = await params;
  if (!UUID_PATTERN.test(id) || !UUID_PATTERN.test(artifactId)) notFound();
  if ((await searchParams).mode === "edit") redirect(artifactRoute(id.toLowerCase(), artifactId.toLowerCase()));
  return null;
}
