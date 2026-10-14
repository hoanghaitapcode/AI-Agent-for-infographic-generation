"use client";

import { EditorHost } from "./EditorHost";
import { EditorSidebar } from "./EditorSidebar";

export function ConnectedEditor({ projectId }: { projectId: string }) {
  return (
    <EditorHost
      projectId={projectId}
      renderTools={(persistence, targetId) => (
        <EditorSidebar
          key={projectId}
          projectId={projectId}
          targetId={targetId}
          persistence={persistence}
        />
      )}
    />
  );
}

