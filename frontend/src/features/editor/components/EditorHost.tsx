"use client";

import { useTranslations } from "next-intl";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";

import { useEffect, useRef, useState, type ComponentType, type ReactNode, type MouseEvent } from "react";
import { useToast } from "@/components/ui/toast";
import Link from "next/link";
import type { NavigationState } from "@/types/navigation";
import { ROUTES } from "@/lib/constants/routes";
import { createTimedRequest } from "@/lib/api/request";
import { getMe } from "@/features/auth/api";
import { APIError } from "@/lib/api/client";
import { createDocumentAPI, type DocumentAPI } from "../api/documents";
import { authenticatedFetch } from "../api/authenticated-fetch";
import { CanvasHost } from "../canvas/CanvasHost";
import { DocumentInspector } from "../canvas/DocumentInspector";
import type { CanvasProps } from "../canvas/types";
import { useDocumentPersistence, type DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import { DocumentSaveToolbar } from "./DocumentSaveToolbar";

import type { DocumentRestoreFn, DocumentRestoreAdapter } from "../persistence";

const liveAPI = createDocumentAPI(authenticatedFetch);

export type EditorHostProps = {
  projectId: string;
  api?: DocumentAPI;
  restoreAdapter?: DocumentRestoreFn | DocumentRestoreAdapter;
  Canvas?: ComponentType<CanvasProps>;
  demo?: boolean;
  embedded?: boolean;
  sessionRequired?: boolean;
  onNavigationStateChange?: (state: NavigationState) => void;
  renderTools?: (persistence: DocumentPersistenceControls, selectedId: string | null) => ReactNode;
};

// Keyed boundary prevents selection/proposal state leaking across projects.
export function EditorHost(props: EditorHostProps) {
  return <EditorSession key={props.projectId} {...props} />;
}

function EditorSession({ projectId, api = liveAPI, restoreAdapter, Canvas = CanvasHost, demo = false, embedded = false, sessionRequired = false, renderTools, onNavigationStateChange }: EditorHostProps) {
  const t = useTranslations();
  const persistence = useDocumentPersistence(projectId, api, restoreAdapter);
  const [selection, setSelection] = useState<string | null | undefined>(undefined);
  const [leaving, setLeaving] = useState(false);
  const notify = useToast();
  const checkingSession = useRef(false);
  const mounted = useRef(false);
  const [sessionPending, setSessionPending] = useState(false);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  useEffect(() => {
    onNavigationStateChange?.({ dirty: persistence.dirty, busy: persistence.phase === "saving" || persistence.phase === "loading" });
    return () => onNavigationStateChange?.({ dirty: false, busy: false });
  }, [onNavigationStateChange, persistence.dirty, persistence.phase]);
  const candidate = selection === undefined ? persistence.draft?.elements.find(element => element.kind === "text")?.id ?? null : selection;
  const selectedId = persistence.draft?.elements.some(element => element.id === candidate) ? candidate : null;
  if (selection && persistence.draft && selectedId === null) setSelection(null);
  const leave = (event: MouseEvent<HTMLAnchorElement>) => {
    if (persistence.readOnly && persistence.draft) { event.preventDefault(); return; }
    if (persistence.dirty) { event.preventDefault(); setLeaving(true); }
  };
  const checkSession = async () => {
    if (checkingSession.current) return;
    checkingSession.current = true;
    const request = createTimedRequest();
    setSessionPending(true);
    try {
      await getMe(request.signal);
      if (!mounted.current) return;
      request.signal.throwIfAborted();
      notify({ id: "session", kind: "success", message: "editor.sessionReady" });
    } catch (error) {
      if (!mounted.current) return;
      notify({ id: "session", kind: "error", message: error instanceof APIError
        ? error.status === 501 ? "editor.authPending" : "editor.sessionInvalid" : "editor.sessionNetwork" });
    } finally {
      request.finish();
      checkingSession.current = false;
      if (mounted.current) setSessionPending(false);
    }
  };
  const Container = embedded ? "section" : "main";
  return <Container className={embedded ? "space-y-6 p-4 sm:p-6" : "mx-auto max-w-6xl space-y-6 px-6 py-8"}>
    {!embedded && <header className="flex flex-wrap items-center justify-between gap-4">
      <h1 className="text-2xl font-semibold">{t("editor.title")}</h1>
      <div className="flex flex-wrap items-center gap-2"><LanguageSwitcher /><ThemeSwitcher /><Link href={ROUTES.projects} onClick={leave} aria-disabled={persistence.phase === "saving" || persistence.phase === "loading"} className="rounded border px-3 py-2">{t("editor.back")}</Link></div>
    </header>}
    {demo && <p className="rounded bg-warning/10 p-3 text-warning">{t("editor.demo")}</p>}
    <DocumentSaveToolbar persistence={persistence} />
    {(sessionRequired || persistence.errorStatus === 401) && <section className="rounded border border-warning/30 p-4" aria-label={t("editor.restoreSession")}>
      <p>{t("editor.relogin")}</p>
      <button type="button" disabled={sessionPending} onClick={() => void checkSession()} className="mt-2 rounded border px-3 py-2 disabled:opacity-50">{t("editor.checkSession")}</button>
    </section>}
    {leaving && <section role="alertdialog" aria-label={t("editor.leaveTitle")} className="rounded border border-warning/30 p-4">
      <p>{t("editor.leaveNotice")}</p>
      <button type="button" onClick={() => setLeaving(false)} className="m-2 rounded border px-3 py-2">{t("editor.stay")}</button>
      <Link href={ROUTES.projects} className="m-2 rounded border px-3 py-2">{t("editor.leave")}</Link>
    </section>}
    {persistence.draft && <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
      <div className="min-w-0 space-y-4">
        <DocumentInspector spec={persistence.draft} readOnly={persistence.readOnly} selectedId={selectedId} onSelectionChange={setSelection} onChange={persistence.updateDraft} />
        <Canvas spec={persistence.draft} readOnly={persistence.readOnly} selectedId={selectedId} onSelectionChange={setSelection} onChange={persistence.updateDraft} />
      </div>
      {renderTools?.(persistence, selectedId)}
    </div>}
  </Container>;
}
