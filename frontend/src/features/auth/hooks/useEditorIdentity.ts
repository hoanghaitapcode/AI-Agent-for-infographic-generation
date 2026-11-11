"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { getMe } from "../api";
import { sessionIdentity } from "../session-identity";
import { createTimedRequest } from "@/lib/api/request";
import type { User } from "../types";

let pending: Promise<User> | null = null;
function resolveIdentity() {
  if (!pending) {
    const request = createTimedRequest();
    pending = getMe(request.signal).finally(() => { request.finish(); pending = null; });
  }
  return pending;
}

export function useEditorIdentity() {
  const identity = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const [ownerId, setOwnerId] = useState(identity.userId);
  const [attempt, setAttempt] = useState(0);
  const [failed, setFailed] = useState(false);
  if (identity.userId && identity.userId !== ownerId) setOwnerId(identity.userId);

  useEffect(() => {
    const current = sessionIdentity.getSnapshot();
    if (current.userId || (current.known && attempt === 0)) return;
    let active = true;
    void resolveIdentity().catch(() => { if (active) setFailed(true); });
    return () => { active = false; };
  }, [attempt]);

  // Keep an already-open draft when the same user's session expires; a different
  // verified account changes ownerId and remounts the document instead.
  return { identity, ownerId, failed, retry: () => { setFailed(false); setAttempt(value => value + 1); } };
}
