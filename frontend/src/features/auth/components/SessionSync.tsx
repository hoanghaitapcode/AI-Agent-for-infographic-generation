"use client";

import { useEffect } from "react";
import { observeSessionChanges } from "../session-change";
import { sessionIdentity } from "../session-identity";
import { refreshSession } from "../session-refresh";

export function SessionSync() {
  useEffect(() => {
    const unsubscribe = observeSessionChanges((_loggedOut, source) => {
      if (source === "remote") {
        sessionIdentity.invalidate();
        void refreshSession();
      }
    });
    const checkActiveSession = () => {
      const identity = sessionIdentity.getSnapshot();
      if (identity.known || identity.checkFailed) void refreshSession();
    };
    window.addEventListener("focus", checkActiveSession);
    return () => {
      unsubscribe();
      window.removeEventListener("focus", checkActiveSession);
    };
  }, []);

  return null;
}
