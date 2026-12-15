"use client";

import { useEffect, useMemo, useRef, useSyncExternalStore } from "react";
import { documentAPI, type DocumentAPI } from "../api/documents";
import {
  DocumentPersistence,
  type DocumentRestoreFn,
  type DocumentRestoreAdapter,
} from "../persistence";
import { useToast } from "@/components/ui/toast";
import { sessionIdentity } from "@/features/auth/session-identity";

export function useDocumentPersistence(
  projectId: string,
  api: DocumentAPI = documentAPI,
  restoreDependency?: DocumentRestoreFn | DocumentRestoreAdapter,
  notifyOnResult = true,
) {
  const notify = useToast();
  const store = useMemo(
    () => new DocumentPersistence(projectId, api, restoreDependency),
    [projectId, api, restoreDependency]
  );
  const state = useSyncExternalStore(store.subscribe, store.snapshot, store.snapshot);
  const mounted = useRef(false);
  const lifetime = useRef(0);
  useEffect(() => {
    const currentLifetime = lifetime;
    mounted.current = true;
    const ownerId = sessionIdentity.getSnapshot().userId;
    let epoch = sessionIdentity.getSnapshot().epoch;
    let reloadCancelledLoad = false;
    const unsubscribeSession = sessionIdentity.subscribe(() => {
      const session = sessionIdentity.getSnapshot();
      if (session.epoch !== epoch) {
        epoch = session.epoch;
        ++currentLifetime.current;
        const state = store.snapshot();
        reloadCancelledLoad ||= state.phase === "loading" && !state.draft;
        store.cancelPending();
      }
      if (reloadCancelledLoad && ownerId && session.known && session.userId === ownerId) {
        reloadCancelledLoad = false;
        void store.load();
      }
    });
    void store.load();
    return () => { unsubscribeSession(); mounted.current = false; ++currentLifetime.current; store.cancelPending(); };
  }, [store]);
  useEffect(() => {
    if (!state.dirty) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [state.dirty]);

  async function report(operation: () => Promise<boolean>, message: string) {
    const scope = lifetime.current;
    const before = store.snapshot();
    if (before.phase === "saving" || before.phase === "loading") return false;
    const success = await operation();
    if (!mounted.current || scope !== lifetime.current) return false;
    if (!notifyOnResult) return success;
    const after = store.snapshot();
    if (success) {
      notify({ id: `document:${projectId}`, kind: "success", message });
    } else if (after !== before && after.error) {
      const failure = after.errorStatus === 401 ? "notifications.documentSessionExpired"
        : after.errorStatus === 409 ? "notifications.documentConflict"
        : after.errorStatus === 404 ? "notifications.documentNotFound"
        : "notifications.documentFailed";
      notify({ id: `document:${projectId}`, kind: "error", message: failure });
    }
    return success;
  }

  async function reportRestore(
    sourceRevision: number,
    options?: { discardDraft?: boolean }
  ) {
    const scope = lifetime.current;
    const before = store.snapshot();
    if (before.phase === "saving" || before.phase === "loading") {
      return { ok: false as const, reason: "busy" as const };
    }
    const result = await store.restore(sourceRevision, options);
    if (!mounted.current || scope !== lifetime.current) {
      return { ok: false as const, reason: "stale_scope" as const };
    }
    if (!notifyOnResult) return result;
    const after = store.snapshot();
    if (result.ok) {
      notify({ id: `document:${projectId}`, kind: "success", message: "notifications.documentRestored" });
    } else if (after !== before && after.error) {
      const failure =
        after.errorStatus === 401
          ? "notifications.documentSessionExpired"
          : after.errorStatus === 409
          ? "notifications.documentConflict"
          : after.errorStatus === 404
          ? "notifications.documentNotFound"
          : "notifications.documentFailed";
      notify({ id: `document:${projectId}`, kind: "error", message: failure });
    }
    return result;
  }

  return {
    ...state,
    store,
    readOnly: !state.draft || state.phase === "saving" || state.phase === "loading",
    canSave: state.dirty && state.phase !== "saving" && state.phase !== "loading" && state.currentRevision === null,
    updateDraft: store.updateDraft,
    save: () => report(store.save, "notifications.documentSaved"),
    applyOperation: (submit: Parameters<DocumentPersistence["applyOperation"]>[0]) =>
      report(() => store.applyOperation(submit), "notifications.proposalApplied"),
    reload: (discardDraft = false) => report(() => store.load(discardDraft), "notifications.documentReloaded"),
    restore: (sourceRevision: number, options?: { discardDraft?: boolean }) =>
      reportRestore(sourceRevision, options),
    subscribeCommit: store.subscribeCommit,
  };
}

export type DocumentPersistenceControls = ReturnType<typeof useDocumentPersistence>;
