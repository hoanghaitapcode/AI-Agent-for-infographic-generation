import { ConnectedEditor } from "../../../../features/editor/components/ConnectedEditor";

export default async function EditorPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ConnectedEditor projectId={id} />;
}
