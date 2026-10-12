"use client";

import { useEffect, useMemo, useSyncExternalStore } from "react";
import { documentAPI, type DocumentAPI } from "../api/documents";
import { DocumentPersistence } from "../persistence";

export function useDocumentPersistence(projectId: string, api: DocumentAPI = documentAPI) {
  const store = useMemo(() => new DocumentPersistence(projectId, api), [projectId, api]);
  const state = useSyncExternalStore(store.subscribe, store.snapshot, store.snapshot);
  useEffect(() => {
    void store.load();
    return store.cancelPending;
  }, [store]);
  useEffect(() => {
    if (!state.dirty) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [state.dirty]);
  return {
    ...state,
    store,
    readOnly: !state.draft || state.phase === "saving" || state.phase === "loading",
    canSave: state.dirty && state.phase !== "saving" && state.phase !== "loading" && state.currentRevision === null,
    updateDraft: store.updateDraft,
    save: store.save,
    applyOperation: store.applyOperation,
    reload: store.load,
  };
}

export type DocumentPersistenceControls = ReturnType<typeof useDocumentPersistence>;
