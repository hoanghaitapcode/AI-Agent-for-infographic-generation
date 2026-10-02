import { EditorHost } from "../../../../features/editor/components/EditorHost";

export default async function EditorPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <EditorHost projectId={id} />;
}
