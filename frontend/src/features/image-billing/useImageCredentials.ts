"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { sessionIdentity } from "@/features/auth/session-identity";
import { imageBillingSessionScope } from "./payload";
import { addImageCredential, listImageCredentials, revokeImageCredential } from "./credentials-api";
import type { ImageCredential, ImageCredentialsState, NewImageCredential } from "./model";

type Probe = "loading" | "unsupported" | "error" | "ready";
type Snapshot = {
  scope: string | null;
  probe: Probe;
  supported: boolean;
  credentials: ImageCredential[];
};

function initial(scope: string | null): Snapshot {
  return { scope, probe: "loading", supported: false, credentials: [] };
}

export function useImageCredentials(scope: string | null, advertised: boolean) {
  const [snapshot, setSnapshot] = useState<Snapshot>(() => initial(scope));
  const [revision, setRevision] = useState(0);
  const readGeneration = useRef(0);
  const readRequest = useRef<AbortController | null>(null);
  const mutationRequest = useRef<AbortController | null>(null);
  const snapshotRef = useRef(snapshot);
  const current = snapshot.scope === scope ? snapshot : initial(scope);

  useEffect(() => {
    snapshotRef.current = snapshot;
  }, [snapshot]);

  useEffect(() => {
    if (!scope || !advertised) return;
    const controller = new AbortController();
    readRequest.current = controller;
    const generation = ++readGeneration.current;
    let active = true;
    const isCurrent = () => active && !controller.signal.aborted &&
      readGeneration.current === generation && imageBillingSessionScope(sessionIdentity.getSnapshot()) === scope;

    // Delaying the status update until the microtask avoids initializing another
    // owner's snapshot synchronously within a render/commit transition.
    void Promise.resolve().then(async () => {
      if (!isCurrent()) return;
      setSnapshot(previous => previous.scope === scope
        ? { ...previous, probe: "loading" }
        : initial(scope));
      try {
        const result = await listImageCredentials(controller.signal);
        if (!isCurrent()) return;
        setSnapshot(previous => result.status === "ready"
          ? { scope, supported: true, probe: "ready", credentials: result.credentials }
          : previous.scope === scope && previous.supported
            ? { ...previous, probe: "error" }
            : { scope, supported: false, probe: "unsupported", credentials: [] });
      } catch {
        if (!isCurrent()) return;
        setSnapshot(previous => previous.scope === scope
          ? { ...previous, probe: "error" }
          : { ...initial(scope), probe: "error" });
      }
    });
    return () => {
      active = false;
      controller.abort("scope_changed");
      if (readRequest.current === controller) readRequest.current = null;
    };
  }, [scope, advertised, revision]);

  useEffect(() => {
    // An old screen's in-flight writes must never render into a new account.
    const unsubscribe = sessionIdentity.subscribe(() => {
      if (imageBillingSessionScope(sessionIdentity.getSnapshot()) !== scope) mutationRequest.current?.abort("scope_changed");
    });
    return () => { unsubscribe(); mutationRequest.current?.abort("scope_changed"); };
  }, [scope, advertised]);

  const mutate = useCallback(async (
    request: (signal: AbortSignal) => Promise<(credentials: ImageCredential[]) => ImageCredential[]>,
  ) => {
    if (!scope || !advertised || snapshotRef.current.scope !== scope ||
        snapshotRef.current.probe !== "ready" || mutationRequest.current ||
        imageBillingSessionScope(sessionIdentity.getSnapshot()) !== scope) {
      throw new Error("Image credentials are not available");
    }
    const controller = new AbortController();
    mutationRequest.current = controller;
    try {
      const update = await request(controller.signal);
      controller.signal.throwIfAborted();
      if (imageBillingSessionScope(sessionIdentity.getSnapshot()) !== scope) throw new Error("Image credential session changed");
      // A GET which started before this write committed cannot repopulate old data.
      ++readGeneration.current;
      readRequest.current?.abort("superseded");
      setSnapshot(previous => previous.scope === scope
        ? { ...previous, probe: "ready", credentials: update(previous.credentials) }
        : previous);
    } finally {
      if (mutationRequest.current === controller) mutationRequest.current = null;
    }
  }, [scope, advertised]);

  const add = useCallback((input: NewImageCredential) => mutate(async signal => {
    const credential = await addImageCredential(input, signal);
    return credentials => [...credentials.filter(item => item.id !== credential.id), credential];
  }), [mutate]);

  const revoke = useCallback((id: string) => mutate(async signal => {
    await revokeImageCredential(id, signal);
    return credentials => credentials.map(item => item.id === id ? { ...item, status: "revoked" } : item);
  }), [mutate]);

  const state: ImageCredentialsState = current.probe === "ready"
    ? { status: "ready", credentials: current.credentials }
    : { status: current.probe === "loading" ? "loading" : "error" };

  return {
    visible: current.supported,
    probe: current.probe,
    state,
    add,
    revoke,
    retry: () => setRevision(value => value + 1),
  };
}
