"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { ArrowLeft, FileImage, Menu, Pencil, Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { Modal } from "@/components/common/Modal";
import { ConfirmDialog } from "@/components/common/ConfirmDialog";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { APIError } from "@/lib/api/client";
import { createTimedRequest } from "@/lib/api/request";
import { sessionIdentity } from "@/features/auth/session-identity";
import { getProject } from "@/features/projects/api";
import type { Project } from "@/features/projects/types";
import type { DocumentSpec } from "@/features/editor/types";
import { GenerationPage } from "@/features/generation/GenerationPage";
import { PlanningWorkspace } from "@/features/generation/planning/PlanningWorkspace";
import { ConnectedEditor } from "@/features/editor/components/ConnectedEditor";
import { planningApi } from "@/features/generation/planning/api";
import type { NavigationState } from "@/types/navigation";
import { createArtifact, deleteArtifact, listArtifacts, updateArtifact } from "./api";
import { artifactRoute, type Artifact, type ArtifactListResponse, type WorkspaceMode } from "./types";
import styles from "./workspace.module.css";

type NameDialog = { kind: "create" } | { kind: "rename"; artifact: Artifact };

export function ProjectWorkspace({ projectId, artifactId, mode = "generate" }: {
  projectId: string; artifactId?: string; mode?: WorkspaceMode;
}) {
  const t = useTranslations("artifacts");
  const router = useRouter();
  const routerRef = useRef(router);
  useEffect(() => { routerRef.current = router; }, [router]);
  const [project, setProject] = useState<Project | null>(null);
  const [items, setItems] = useState<Artifact[]>([]);
  const [createdDocument, setCreatedDocument] = useState<DocumentSpec | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const [pending, setPending] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [planningEnabledFor, setPlanningEnabledFor] = useState<string | null>(null);
  const [nameDialog, setNameDialog] = useState<NameDialog | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Artifact | null>(null);
  const [name, setName] = useState("");
  const [mutationFailed, setMutationFailed] = useState(false);
  const [navigationState, setNavigationState] = useState<NavigationState>({ dirty: false, busy: false });
  const [leaveOpen, setLeaveOpen] = useState(false);
  const navigation = useRef(navigationState);
  const pendingAction = useRef<(() => void) | null>(null);
  const mounted = useRef(false);
  const running = useRef(false);
  const mutationRequest = useRef<ReturnType<typeof createTimedRequest> | null>(null);
  const navigating = useRef(false);
  const listVersion = useRef(0);
  const [readEpoch, setReadEpoch] = useState(() => sessionIdentity.getSnapshot().epoch);
  const startup = useRef<{
    projectId: string; retry: number; epoch: number; cancel: () => void; promise: Promise<[Project, ArtifactListResponse]>;
  } | null>(null);
  const selected = items.find(item => item.id === artifactId);
  const selectedId = selected?.id;
  const firstArtifactId = items[0]?.id;
  const analyzing = mode === "analysis";
  const planningScope = useRef<{ id: string; available: boolean } | null>(null);
  const currentDestination = artifactId ? artifactRoute(projectId, artifactId, mode) : `/projects/${projectId}`;
  const destination = useRef(currentDestination);
  useEffect(() => { destination.current = currentDestination; }, [currentDestination]);

  useEffect(() => {
    mounted.current = true;
    let epoch = sessionIdentity.getSnapshot().epoch;
    const unsubscribe = sessionIdentity.subscribe(() => {
      const next = sessionIdentity.getSnapshot();
      if (next.epoch !== epoch) {
        epoch = next.epoch;
        listVersion.current += 1;
        startup.current?.cancel();
        startup.current = null;
        mutationRequest.current?.cancel("session_changed");
        planningScope.current = null;
        setPlanningEnabledFor(null);
        setMobileOpen(false);
        setNameDialog(null);
        setDeleteTarget(null);
        setLeaveOpen(false);
        pendingAction.current = null;
      }
      if (next.userId) setReadEpoch(next.epoch);
    });
    return () => { unsubscribe(); mounted.current = false; listVersion.current += 1; };
  }, []);
  useEffect(() => { navigating.current = false; }, [artifactId, mode]);

  useEffect(() => {
    if (!selectedId || analyzing || sessionIdentity.getSnapshot().epoch !== readEpoch) return;
    if (planningScope.current?.id === selectedId) return;
    let current = true;
    planningApi({ projectId, artifactId: selectedId }).workspace().then(({ workspace, articlePlanning }) => {
      if (current && sessionIdentity.getSnapshot().epoch === readEpoch) {
        const available = Boolean(
        workspace.projectId === projectId && workspace.artifactId === selectedId &&
        ((articlePlanning?.enabled && articlePlanning.schemaVersion === 1) || workspace.version > 0),
        );
        planningScope.current = { id: selectedId, available };
        setPlanningEnabledFor(available ? selectedId : null);
      }
    }).catch(() => { if (current && sessionIdentity.getSnapshot().epoch === readEpoch) setPlanningEnabledFor(null); });
    return () => { current = false; };
  }, [projectId, selectedId, analyzing, readEpoch]);

  const reportPlanningAvailability = useCallback((available: boolean) => {
    if (!selectedId) return;
    planningScope.current = { id: selectedId, available };
    setPlanningEnabledFor(available ? selectedId : null);
  }, [selectedId]);

  const handleAuthError = useCallback((error: unknown, epoch: number) => {
    if (!(error instanceof APIError) || error.status !== 401) return false;
    sessionIdentity.end(epoch);
    return true;
  }, []);

  const reloadArtifacts = useCallback(async () => {
    if (sessionIdentity.getSnapshot().epoch !== readEpoch) return;
    const version = ++listVersion.current;
    const request = createTimedRequest();
    try {
      const result = await listArtifacts(projectId, request.signal);
      if (!mounted.current || version !== listVersion.current) return;
      setItems(result.items); setLoadFailed(false);
    } catch (error) {
      if (!mounted.current || version !== listVersion.current) return;
      if (!handleAuthError(error, readEpoch)) setLoadFailed(true);
    } finally { request.finish(); }
  }, [projectId, handleAuthError, readEpoch]);

  const [retry, setRetry] = useState(0);
  useEffect(() => {
    if (sessionIdentity.getSnapshot().epoch !== readEpoch) return;
    let active = true;
    const version = ++listVersion.current;
    if (!startup.current || startup.current.projectId !== projectId || startup.current.retry !== retry || startup.current.epoch !== readEpoch) {
      const request = createTimedRequest();
      const entry = { projectId, retry, epoch: readEpoch, cancel: request.cancel, promise: Promise.all([getProject(projectId, request.signal), listArtifacts(projectId, request.signal)]).then(result => {
        request.signal.throwIfAborted(); return result;
      }) };
      startup.current = entry;
      void entry.promise.finally(() => { request.finish(); if (startup.current === entry) startup.current = null; }).catch(() => {});
    }
    startup.current.promise
      .then(([info, result]) => {
        if (!active || version !== listVersion.current) return;
        setProject(info); setItems(result.items); setLoading(false); setLoadFailed(false);
      }).catch(error => {
        if (!active || version !== listVersion.current) return;
        if (!handleAuthError(error, readEpoch)) { setLoadFailed(true); setLoading(false); }
      });
    return () => { active = false; };
  }, [projectId, retry, handleAuthError, readEpoch]);

  useEffect(() => {
    if (loading || loadFailed || artifactId || !firstArtifactId || navigating.current || sessionIdentity.getSnapshot().epoch !== readEpoch) return;
    navigating.current = true;
    routerRef.current.replace(artifactRoute(projectId, firstArtifactId));
  }, [projectId, artifactId, firstArtifactId, loading, loadFailed, readEpoch]);

  const updateArtifactState = useCallback((id: string, change: Pick<Artifact, "revision" | "prompt" | "layoutId" | "variantId" | "styleId">) => {
    setItems(previous => previous.map(item => item.id === id && (item.revision !== change.revision || item.prompt !== change.prompt || item.styleId !== change.styleId || item.layoutId !== change.layoutId || item.variantId !== change.variantId)
      ? { ...item, ...change } : item));
    setCreatedDocument(current => current?.documentId === id ? null : current);
  }, []);

  const reportNavigationState = useCallback((state: NavigationState) => {
    navigation.current = state;
    setNavigationState(state);
  }, []);

  function guard(action: () => void) {
    if (running.current || navigating.current || navigation.current.busy || sessionIdentity.getSnapshot().epoch !== readEpoch) return;
    if (navigation.current.dirty) { pendingAction.current = action; setLeaveOpen(true); }
    else action();
  }

  const flushing = useRef(false);
  function navigate(href: string) {
    if (href === destination.current) { setMobileOpen(false); return; }
    const go = () => { navigating.current = true; setMobileOpen(false); router.push(href); };
    const { flush, dirty, busy } = navigation.current;
    if (flushing.current || running.current || navigating.current || busy) return;
    if (!dirty || !flush) return guard(go);
    const origin = destination.current;
    flushing.current = true;
    void flush().then(saved => {
      flushing.current = false;
      if (!mounted.current || origin !== destination.current || sessionIdentity.getSnapshot().epoch !== readEpoch) return;
      if (saved) go();
      else guard(go);
    });
  }

  // Guard links from the workspace shell and the active artifact tool.
  useEffect(() => {
    function click(event: MouseEvent) {
      if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const anchor = event.target instanceof Element ? event.target.closest("a") : null;
      if (!(anchor instanceof HTMLAnchorElement) || anchor.target === "_blank" || anchor.hasAttribute("download")) return;
      const url = new URL(anchor.href);
      if (url.origin !== window.location.origin || `${url.pathname}${url.search}` === destination.current) return;
      if (!navigation.current.dirty && !navigation.current.busy && !running.current) return;
      event.preventDefault(); event.stopPropagation();
      if (navigation.current.busy || running.current) return;
      pendingAction.current = () => { navigating.current = true; router.push(`${url.pathname}${url.search}${url.hash}`); };
      setLeaveOpen(true);
    }
    function beforeUnload(event: BeforeUnloadEvent) {
      if (navigation.current.dirty || navigation.current.busy || running.current) {
        event.preventDefault(); event.returnValue = "";
      }
    }
    // The Navigation API can cancel a history traversal before Next changes the
    // route. Other browsers still receive the unload guard for full-page exits.
    type TraverseEvent = Event & { navigationType: string; canIntercept: boolean; hashChange: boolean; destination: { url: string } };
    const browserNavigation = (window as Window & { navigation?: EventTarget }).navigation;
    function traverse(rawEvent: Event) {
      const event = rawEvent as TraverseEvent;
      if (event.navigationType !== "traverse" || !event.canIntercept || !event.cancelable || event.hashChange) return;
      if (!navigation.current.dirty && !navigation.current.busy && !running.current) return;
      event.preventDefault();
      if (navigation.current.busy || running.current) return;
      const url = new URL(event.destination.url);
      pendingAction.current = () => { navigating.current = true; router.push(`${url.pathname}${url.search}${url.hash}`); };
      setLeaveOpen(true);
    }
    document.addEventListener("click", click, true);
    window.addEventListener("beforeunload", beforeUnload);
    browserNavigation?.addEventListener("navigate", traverse);
    return () => {
      document.removeEventListener("click", click, true);
      window.removeEventListener("beforeunload", beforeUnload);
      browserNavigation?.removeEventListener("navigate", traverse);
    };
  }, [router]);

  function openName(dialog: NameDialog) {
    setMobileOpen(false); setMutationFailed(false);
    setName(dialog.kind === "rename" ? dialog.artifact.name : ""); setNameDialog(dialog);
  }

  async function saveName(event: FormEvent) {
    event.preventDefault();
    if (!nameDialog || !name.trim() || running.current || navigation.current.busy || sessionIdentity.getSnapshot().epoch !== readEpoch) return;
    running.current = true; setPending(true); setMutationFailed(false);
    ++listVersion.current;
    const request = createTimedRequest();
    mutationRequest.current = request;
    try {
      const result = nameDialog.kind === "create"
        ? await createArtifact(projectId, name.trim(), request.signal)
        : await updateArtifact(projectId, nameDialog.artifact.id, { name: name.trim() }, request.signal);
      if (!mounted.current || sessionIdentity.getSnapshot().epoch !== readEpoch) return;
      ++listVersion.current;
      setItems(previous => nameDialog.kind === "create" ? [...previous, result.artifact] : previous.map(item => item.id === result.artifact.id ? result.artifact : item));
      setNameDialog(null);
      if (nameDialog.kind === "create") {
        if ("document" in result) setCreatedDocument(result.document as DocumentSpec);
        // Navigation confirmation already happened before opening the create form.
        navigating.current = true; router.push(artifactRoute(projectId, result.artifact.id));
      }
    } catch (error) {
      if (mounted.current && sessionIdentity.getSnapshot().epoch === readEpoch && !handleAuthError(error, readEpoch)) setMutationFailed(true);
    } finally {
      request.finish(); mutationRequest.current = null; running.current = false;
      if (mounted.current) setPending(false);
    }
  }

  async function remove() {
    if (!deleteTarget || running.current || navigation.current.busy || sessionIdentity.getSnapshot().epoch !== readEpoch) throw new Error("busy");
    running.current = true; setPending(true); ++listVersion.current;
    const request = createTimedRequest();
    mutationRequest.current = request;
    try {
      await deleteArtifact(projectId, deleteTarget.id, request.signal);
      if (!mounted.current || sessionIdentity.getSnapshot().epoch !== readEpoch) return;
      ++listVersion.current;
      const remaining = items.filter(item => item.id !== deleteTarget.id);
      setItems(remaining);
      if (deleteTarget.id === artifactId) {
        navigating.current = true;
        router.replace(remaining[0] ? artifactRoute(projectId, remaining[0].id) : `/projects/${projectId}`);
      }
    } catch (error) {
      if (mounted.current && sessionIdentity.getSnapshot().epoch === readEpoch) handleAuthError(error, readEpoch);
      throw error;
    } finally {
      request.finish(); mutationRequest.current = null; running.current = false;
      if (mounted.current) setPending(false);
    }
  }

  const locked = pending || navigationState.busy;
  const tools: WorkspaceMode[] = ["generate", "layers"];
  if (planningEnabledFor === selected?.id || mode === "analysis") tools.splice(1, 0, "analysis");
  function artifactList() {
    return <>
      <div className={styles.sideHeading}><h2>{t("listTitle")}</h2><span>{items.length}</span></div>
      <Button variant={items.length ? "default" : "outline"} disabled={locked || loading || !project} onClick={() => guard(() => openName({ kind: "create" }))}><Plus size={16} />{t("create")}</Button>
      <nav aria-label={t("listTitle")} className={styles.list}>
        {items.map(item => <div key={item.id} className={styles.item} data-selected={item.id === artifactId}>
          <button className={styles.select} disabled={locked} aria-current={item.id === artifactId ? "page" : undefined} onClick={() => navigate(artifactRoute(projectId, item.id))}><FileImage size={17} /><span>{item.name}</span></button>
          <Button size="icon" variant="ghost" disabled={locked} aria-label={t("renameNamed", { name: item.name })} onClick={() => openName({ kind: "rename", artifact: item })}><Pencil size={15} /></Button>
          <Button size="icon" variant="ghost" disabled={locked} aria-label={t("deleteNamed", { name: item.name })} onClick={() => guard(() => { setMobileOpen(false); setDeleteTarget(item); })}><Trash2 size={15} /></Button>
        </div>)}
      </nav>
    </>;
  }

  return <div className={`app-theme ${styles.shell}`}>
    <aside className={styles.sidebar}><Link href="/projects" className={styles.back}><ArrowLeft size={16} />{t("backProjects")}</Link><p className={styles.projectName}>{project?.name ?? t("workspace")}</p>{artifactList()}</aside>
    <div className={styles.workspace}>
      <header className={styles.header}>
        <Sheet open={mobileOpen} onOpenChange={setMobileOpen}><SheetTrigger asChild><Button variant="outline" className={styles.mobileMenu} aria-label={t("openSidebar")}><Menu />{t("listTitle")}</Button></SheetTrigger>
          <SheetContent className={`app-theme ${styles.mobileSidebar}`}><SheetTitle>{t("listTitle")}</SheetTitle><SheetDescription>{project?.name ?? t("workspace")}</SheetDescription><Link href="/projects" className={styles.back}><ArrowLeft size={16} />{t("backProjects")}</Link>{artifactList()}</SheetContent>
        </Sheet>
        <div className={styles.heading}>
          {selected && <p>{project?.name ?? t("workspace")}</p>}
          <h1>{selected?.name ?? project?.name ?? t("workspace")}</h1>
        </div>
        <div className={styles.theme}><ThemeSwitcher /></div>
        {selected && <nav className={styles.tabs} aria-label={t("contentTabs")}>
          {tools.map(tab => <button key={tab} aria-current={mode === tab ? "page" : undefined} disabled={locked} onClick={() => navigate(artifactRoute(projectId, selected.id, tab))}>{t(tab)}</button>)}
        </nav>}
        <div role="status" className={styles.notice}>
          {navigationState.busy && <span>{t("waitForSave")}</span>}
        </div>
      </header>
      {loadFailed && <div role="alert" className={styles.error}><p>{t("loadFailed")}</p><Button variant="outline" onClick={() => { if (!project) { setLoading(true); setRetry(value => value + 1); } else void reloadArtifacts(); }}>{t("retry")}</Button></div>}
      <main className={styles.content}>
        {loading ? <p role="status" className={styles.empty}>{t("loading")}</p>
          : selected ? mode === "analysis"
              ? <PlanningWorkspace key={`${projectId}:${selected.id}:analysis`} projectId={projectId} artifactId={selected.id} onNavigationStateChange={reportNavigationState} onArtifactsChanged={reloadArtifacts} onAvailabilityChange={reportPlanningAvailability} />
              : mode === "layers"
                ? <ConnectedEditor projectId={projectId} artifactId={selected.id} embedded onNavigationStateChange={reportNavigationState} />
              : <GenerationPage key={`${projectId}:${selected.id}:generate`} projectId={projectId} artifactId={selected.id} embedded initialPrompt={selected.prompt}
                  initialProject={project ?? undefined} initialArtifact={selected} initialDocument={createdDocument?.documentId === selected.id ? createdDocument : undefined}
                  onArtifactChanged={updateArtifactState} onNavigationStateChange={reportNavigationState} />
            : !loadFailed && <section className={styles.empty}><FileImage size={40} /><h2>{t(artifactId ? "notFound" : "emptyTitle")}</h2><p>{t(artifactId ? "notFoundHelp" : "emptyHelp")}</p><Button disabled={locked} onClick={() => guard(() => openName({ kind: "create" }))}><Plus />{t("create")}</Button></section>}
      </main>
    </div>
    <Modal open={nameDialog !== null} onOpenChange={open => { if (!open) setNameDialog(null); }} title={t(nameDialog?.kind === "rename" ? "renameTitle" : "createTitle")} description={t("nameHelp")} busy={pending}>
      <form onSubmit={saveName} className={styles.form}><label htmlFor="artifact-name">{t("nameLabel")}</label><Input id="artifact-name" autoFocus required maxLength={120} value={name} disabled={pending} onChange={event => { setName(event.target.value); setMutationFailed(false); }} aria-describedby={mutationFailed ? "artifact-name-error" : undefined} />
        {mutationFailed && <p id="artifact-name-error" role="alert">{t("saveFailed")}</p>}
        <div className={styles.actions}><Button type="button" variant="outline" disabled={pending} onClick={() => setNameDialog(null)}>{t("cancel")}</Button><Button type="submit" disabled={locked || !name.trim()}>{t(pending ? "saving" : "save")}</Button></div>
      </form>
    </Modal>
    <ConfirmDialog key={deleteTarget?.id ?? "delete"} open={deleteTarget !== null} onOpenChange={open => { if (!open && !running.current) setDeleteTarget(null); }} title={t("deleteTitle")} description={t("deleteDescription", { name: deleteTarget?.name ?? "" })} confirmLabel={t("delete")} cancelLabel={t("cancel")} pendingLabel={t("deleting")} errorMessage={t("deleteFailed")} onConfirm={remove} />
    <ConfirmDialog open={leaveOpen} onOpenChange={open => { setLeaveOpen(open); if (!open) pendingAction.current = null; }} title={t("discardTitle")} description={t("discardDescription")} confirmLabel={t("discard")} cancelLabel={t("stay")} pendingLabel={t("leaving")} errorMessage={t("waitForSave")} onConfirm={async () => {
      if (running.current || navigation.current.busy) throw new Error("busy");
      const action = pendingAction.current; pendingAction.current = null; action?.();
    }} />
  </div>;
}
