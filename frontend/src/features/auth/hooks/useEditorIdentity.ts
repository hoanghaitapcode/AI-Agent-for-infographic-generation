"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { sessionIdentity } from "../session-identity";
import { refreshSession } from "../session-refresh";

export function useEditorIdentity() {
  const identity = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const [ownerId, setOwnerId] = useState(identity.userId);
  if (identity.userId && identity.userId !== ownerId) setOwnerId(identity.userId);

  useEffect(() => {
    if (!sessionIdentity.getSnapshot().known) void refreshSession();
  }, []);

  // Keep an already-open draft when the same user's session expires; a different
  // verified account changes ownerId and remounts the document instead.
  return { identity, ownerId, failed: identity.checkFailed, retry: refreshSession };
}
