"use client";

import { EditorHost } from "./EditorHost";
import { EditProposalPanel } from "./EditProposalPanel";

export function ConnectedEditor({ projectId }: { projectId: string }) {
  return <EditorHost projectId={projectId} renderTools={(persistence, targetId) =>
    <EditProposalPanel key={targetId} projectId={projectId} targetId={targetId} persistence={persistence} />} />;
}
