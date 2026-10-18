"use client";

import { useHomeContext } from "@/components/layouts/HomeContext";
import { EditorDemo } from "./EditorDemo";

export function WorkspaceDemo() {
  const { reportNavigationState } = useHomeContext();
  return <EditorDemo onNavigationStateChange={reportNavigationState} />;
}
