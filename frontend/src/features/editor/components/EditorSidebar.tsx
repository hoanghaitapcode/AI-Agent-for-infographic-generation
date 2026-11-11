"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { versionCache } from "@/features/data-versions/cache";
import type { DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import type { ImageElement } from "../types";
import { EditProposalPanel } from "./EditProposalPanel";
import { ImageGenerationPanel } from "@/features/images/components/ImageGenerationPanel";
import { VersionHistoryPanel } from "@/features/data-versions/components/VersionHistoryPanel";
import type { EditAPI } from "../api/edits";
import type { VersionAPI } from "@/features/data-versions/types";
import type { imageAPI } from "@/features/images/api";

export type EditorTab = "text" | "image" | "history";

const TAB_ORDER: EditorTab[] = ["text", "image", "history"];

export interface EditorSidebarProps {
  projectId: string;
  userId?: string;
  sessionEpoch?: number;
  targetId: string | null;
  persistence: DocumentPersistenceControls;
  artifactId?: string;
  clients?: { edit: EditAPI; image: typeof imageAPI; version: VersionAPI };
}

export function EditorSidebar({ projectId, targetId, persistence, clients, artifactId, userId, sessionEpoch }: EditorSidebarProps) {
  const t = useTranslations("editor");
  const cacheScope = useMemo(() => ({ userId: userId ?? "", projectId, artifactId: artifactId ?? null, sessionEpoch: sessionEpoch ?? 0 }), [userId, projectId, artifactId, sessionEpoch]);
  const store = persistence.store;
  useEffect(() => {
    let revision = store.snapshot().savedRevision;
    return store.subscribe(() => {
      const next = store.snapshot().savedRevision;
      if (next !== revision) { revision = next; versionCache.invalidateList(cacheScope); }
    });
  }, [store, cacheScope]);
  const [overrideTab, setOverrideTab] = useState<EditorTab | null>(null);
  const [prevTargetId, setPrevTargetId] = useState<string | null>(targetId);
  const tabRefs = useRef<(HTMLButtonElement | null)[]>([]);

  // Khi selection thay đổi, reset override tab để ưu tiên ngữ cảnh phần tử được chọn
  if (prevTargetId !== targetId) {
    setPrevTargetId(targetId);
    setOverrideTab(null);
  }

  const selectedElement = persistence.draft?.elements.find((el) => el.id === targetId);

  // Suy luận tab active dựa trên override của người dùng hoặc loại element được chọn
  const activeTab: EditorTab =
    overrideTab ?? (selectedElement?.kind === "image" ? "image" : "text");

  const targetImageElement =
    selectedElement?.kind === "image"
      ? (selectedElement as ImageElement)
      : (persistence.draft?.elements.find((el) => el.kind === "image") as ImageElement | undefined) ??
        null;

  const handleTabKeyDown = (event: React.KeyboardEvent, index: number) => {
    let next: number | null = null;
    if (event.key === "ArrowRight" || event.key === "ArrowDown") next = (index + 1) % TAB_ORDER.length;
    else if (event.key === "ArrowLeft" || event.key === "ArrowUp") next = (index - 1 + TAB_ORDER.length) % TAB_ORDER.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = TAB_ORDER.length - 1;
    if (next === null) return;
    event.preventDefault();
    setOverrideTab(TAB_ORDER[next]);
    tabRefs.current[next]?.focus();
  };

  const tabClassName = (tab: EditorTab) =>
    `flex-1 min-w-0 flex items-center justify-center gap-1.5 rounded-lg py-2 text-xs font-semibold transition-all ${
      activeTab === tab
        ? "bg-card text-foreground shadow-xs"
        : "text-muted-foreground hover:text-foreground"
    }`;

  const renderTab = (tab: EditorTab, icon: string, label: string) => {
    const index = TAB_ORDER.indexOf(tab);
    return (
      <button
        key={tab}
        type="button"
        role="tab"
        id={`editor-tab-${tab}`}
        ref={(el) => { tabRefs.current[index] = el; }}
        aria-selected={activeTab === tab}
        aria-controls={`editor-tabpanel-${tab}`}
        tabIndex={activeTab === tab ? 0 : -1}
        onClick={() => setOverrideTab(tab)}
        onKeyDown={(event) => handleTabKeyDown(event, index)}
        className={tabClassName(tab)}
      >
        <span aria-hidden="true">{icon}</span>
        <span className="truncate">{label}</span>
      </button>
    );
  };

  return (
    <div className="flex flex-col space-y-4">
      {/* THANH ĐIỀU HƯỚNG TAB */}
      <div role="tablist" aria-label={t("tabs.label")} className="flex rounded-xl border border-border bg-muted/60 p-1 shadow-xs">
        {renderTab("text", "✍️", t("tabs.text"))}
        {renderTab("image", "🖼️", t("tabs.image"))}
        {renderTab("history", "🕒", t("tabs.history"))}
      </div>

      {/* NỘI DUNG TỪNG TAB */}
      <div
        role="tabpanel"
        id={`editor-tabpanel-${activeTab}`}
        aria-labelledby={`editor-tab-${activeTab}`}
        className="min-w-0"
      >
        {activeTab === "text" && (
          <EditProposalPanel
            api={clients?.edit}
            key={targetId}
            projectId={projectId}
            targetId={targetId}
            persistence={persistence}
          />
        )}

        {activeTab === "image" && (
          <div className="rounded-xl border border-border bg-card p-4 shadow-sm">
            <h2 className="text-base font-semibold mb-3">{t("tabs.media")}</h2>
            <ImageGenerationPanel
              userId={userId ?? ""}
              artifactId={artifactId ?? null}
              sessionEpoch={sessionEpoch ?? 0}
              api={clients?.image}
              projectId={projectId}
              targetElement={targetImageElement}
              baseRevision={persistence.savedRevision ?? 1}
              persistence={persistence.store}
            />
          </div>
        )}

        {activeTab === "history" && (
          <VersionHistoryPanel
            api={clients?.version}
            userId={userId}
            artifactId={artifactId ?? null}
            sessionEpoch={sessionEpoch}
            projectId={projectId}
            baseRevision={persistence.savedRevision ?? 1}
            restoreAction={persistence.restore}
            isDirty={persistence.dirty}
            subscribeCommit={persistence.subscribeCommit}
            storeError={persistence.error}
            storeErrorStatus={persistence.errorStatus}
            storeCurrentRevision={persistence.currentRevision}
          />
        )}
      </div>
    </div>
  );
}
