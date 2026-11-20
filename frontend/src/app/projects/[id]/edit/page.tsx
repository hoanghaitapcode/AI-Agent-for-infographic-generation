import { notFound, redirect } from "next/navigation";
import { UUID_PATTERN } from "@/features/artifacts/types";
import { generationRoute } from "@/lib/constants/routes";

export default async function LegacyEditorPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  if (!UUID_PATTERN.test(id)) notFound();
  redirect(generationRoute(id.toLowerCase()));
}
