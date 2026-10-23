"use client";

import { useEffect, useMemo, useState } from "react";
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

  return (
    <div className="flex flex-col space-y-4">
      {/* THANH ĐIỀU HƯỚNG TAB */}
      <div className="flex rounded-xl border border-border bg-muted/60 p-1 shadow-xs">
        <button
          type="button"
          onClick={() => setOverrideTab("text")}
          className={`flex-1 flex items-center justify-center gap-1.5 rounded-lg py-2 text-xs font-semibold transition-all ${
            activeTab === "text"
              ? "bg-card text-foreground shadow-xs"
              : "text-muted-foreground hover:text-foreground"
          }`}
        >
          <span>✍️</span>
          <span>Văn bản AI</span>
        </button>

        <button
          type="button"
          onClick={() => setOverrideTab("image")}
          className={`flex-1 flex items-center justify-center gap-1.5 rounded-lg py-2 text-xs font-semibold transition-all ${
            activeTab === "image"
              ? "bg-card text-foreground shadow-xs"
              : "text-muted-foreground hover:text-foreground"
          }`}
        >
          <span>🖼️</span>
          <span>Ảnh minh họa</span>
        </button>

        <button
          type="button"
          onClick={() => setOverrideTab("history")}
          className={`flex-1 flex items-center justify-center gap-1.5 rounded-lg py-2 text-xs font-semibold transition-all ${
            activeTab === "history"
              ? "bg-card text-foreground shadow-xs"
              : "text-muted-foreground hover:text-foreground"
          }`}
        >
          <span>🕒</span>
          <span>Lịch sử & Xuất</span>
        </button>
      </div>

      {/* NỘI DUNG TỪNG TAB */}
      <div className="min-w-0">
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
            <h2 className="text-base font-semibold mb-3">Minh họa & Hình ảnh</h2>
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
