"use client";

import { useMemo } from "react";
import { EditorHost } from "../components/EditorHost";
import { createDemoAPI } from "./demo-api";
import { createDemoEditAPI } from "./demo-edits";
import { EditProposalPanel } from "../components/EditProposalPanel";
import type { NavigationState } from "@/types/navigation";

export function EditorDemo({ onNavigationStateChange }: { onNavigationStateChange?: (state: NavigationState) => void }) {
  const api = useMemo(() => createDemoAPI(), []);
  const edits = useMemo(() => createDemoEditAPI(api), [api]);
  return <EditorHost projectId="demo" api={api} demo onNavigationStateChange={onNavigationStateChange} renderTools={(persistence, targetId) =>
    <EditProposalPanel key={targetId} projectId="demo" targetId={targetId} persistence={persistence} api={edits} mock />} />;
}
