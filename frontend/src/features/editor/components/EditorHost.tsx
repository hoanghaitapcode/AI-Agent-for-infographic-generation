"use client";

import { useTranslations } from "next-intl";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";

import { useRef, useState, type ComponentType, type ReactNode, type MouseEvent } from "react";
import { useToast } from "@/components/ui/toast";
import { createDocumentAPI, type DocumentAPI } from "../api/documents";
import { authenticatedFetch } from "../api/authenticated-fetch";
import { PlaceholderCanvas, type CanvasProps } from "../canvas/PlaceholderCanvas";
import { useDocumentPersistence, type DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import { DocumentSaveToolbar } from "./DocumentSaveToolbar";

const liveAPI = createDocumentAPI(authenticatedFetch);

export type EditorHostProps = {
  projectId: string;
  api?: DocumentAPI;
  Canvas?: ComponentType<CanvasProps>;
  demo?: boolean;
  renderTools?: (persistence: DocumentPersistenceControls, selectedId: string | null) => ReactNode;
};

// Keyed boundary prevents selection/proposal state leaking across projects.
export function EditorHost(props: EditorHostProps) {
  return <EditorSession key={props.projectId} {...props} />;
}

function EditorSession({ projectId, api = liveAPI, Canvas = PlaceholderCanvas, demo = false, renderTools }: EditorHostProps) {
  const t = useTranslations();
  const persistence = useDocumentPersistence(projectId, api);
  const [selection, setSelection] = useState<string | null>(null);
  const [leaving, setLeaving] = useState(false);
  const notify = useToast();
  const checkingSession = useRef(false);
  const [sessionPending, setSessionPending] = useState(false);
  const selectedId = selection ?? persistence.draft?.elements.find((element) => element.kind === "text")?.id ?? null;
  const leave = (event: MouseEvent<HTMLAnchorElement>) => {
    if (persistence.readOnly && persistence.draft) { event.preventDefault(); return; }
    if (persistence.dirty) { event.preventDefault(); setLeaving(true); }
  };
  const checkSession = async () => {
    if (checkingSession.current) return;
    checkingSession.current = true;
    setSessionPending(true);
    try {
      const response = await authenticatedFetch("/api/v1/auth/me", { cache: "no-store" });
      notify({ id: "session", kind: response.ok ? "success" : "error", message: response.ok ? "editor.sessionReady"
        : response.status === 501 ? "editor.authPending" : "editor.sessionInvalid" });
    } catch {
      notify({ id: "session", kind: "error", message: "editor.sessionNetwork" });
    } finally {
      checkingSession.current = false;
      setSessionPending(false);
    }
  };
  return <main className="mx-auto max-w-6xl space-y-6 px-6 py-8">
    <header className="flex flex-wrap items-center justify-between gap-4">
      <h1 className="text-2xl font-semibold">{t("editor.title")}</h1>
      <div className="flex flex-wrap items-center gap-2"><LanguageSwitcher /><ThemeSwitcher /><a href="/projects" onClick={leave} aria-disabled={persistence.phase === "saving" || persistence.phase === "loading"} className="rounded border px-3 py-2">{t("editor.back")}</a></div>
    </header>
    {demo && <p className="rounded bg-warning/10 p-3 text-warning">{t("editor.demo")}</p>}
    <DocumentSaveToolbar persistence={persistence} />
    {persistence.errorStatus === 401 && <section className="rounded border border-warning/30 p-4" aria-label={t("editor.restoreSession")}>
      <p>{t("editor.relogin")}</p>
      <button type="button" disabled={sessionPending} onClick={() => void checkSession()} className="mt-2 rounded border px-3 py-2 disabled:opacity-50">{t("editor.checkSession")}</button>
    </section>}
    {leaving && <section role="alertdialog" aria-label={t("editor.leaveTitle")} className="rounded border border-warning/30 p-4">
      <p>{t("editor.leaveNotice")}</p>
      <button type="button" onClick={() => setLeaving(false)} className="m-2 rounded border px-3 py-2">{t("editor.stay")}</button>
      <a href="/projects" className="m-2 rounded border px-3 py-2">{t("editor.leave")}</a>
    </section>}
    {persistence.draft && <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
      <Canvas spec={persistence.draft} readOnly={persistence.readOnly} selectedId={selectedId} onSelect={setSelection} onChange={persistence.updateDraft} />
      {renderTools?.(persistence, selectedId)}
    </div>}
  </main>;
}
