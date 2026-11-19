import { notFound } from "next/navigation";
import { UUID_PATTERN } from "@/features/artifacts/types";

export default async function Page({ params }: { params: Promise<{ artifactId: string }> }) {
  const { artifactId } = await params;
  if (!UUID_PATTERN.test(artifactId)) notFound();
  return null;
}
