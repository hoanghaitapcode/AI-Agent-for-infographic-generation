"use client";

import { useEffect, useSyncExternalStore } from "react";
import { sessionIdentity } from "@/features/auth/session-identity";
import { account, type Account } from "./api";

const listeners = new Set<() => void>();
type Snapshot = { epoch: number; data?: Account; failed?: boolean };
const initial: Snapshot = { epoch: -1 };
let current = initial;
let request: AbortController | undefined;
let users = 0;

function publish(snapshot: Snapshot) {
  current = snapshot;
  listeners.forEach(listener => listener());
}

export function refreshWallet() {
  const { epoch, userId } = sessionIdentity.getSnapshot();
  if (!users || !userId) return;
  request?.abort();
  const controller = new AbortController();
  request = controller;
  const active = () => !controller.signal.aborted && epoch === sessionIdentity.getSnapshot().epoch;
  account(controller.signal).then(data => {
    if (active()) publish({ epoch, data });
  }).catch(() => {
    if (active()) publish({ epoch, failed: true });
  });
}

export function updateWalletBalance(balance?: Pick<Account, "available" | "held">) {
  const { epoch } = sessionIdentity.getSnapshot();
  if (!balance || !current.data || current.epoch !== epoch) {
    refreshWallet();
    return;
  }
  // A pre-credit account request must not overwrite the committed snapshot.
  request?.abort();
  publish({ epoch, data: { ...current.data, ...balance } });
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function useWallet(enabled: boolean) {
  const { epoch, userId } = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const snapshot = useSyncExternalStore(subscribe, () => current, () => initial);
  useEffect(() => {
    if (!enabled || !userId) return;
    if (++users === 1 || current.epoch !== epoch && !request) {
      refreshWallet();
      window.addEventListener("focus", refreshWallet);
    }
    return () => {
      if (--users === 0) {
        window.removeEventListener("focus", refreshWallet);
        request?.abort();
        request = undefined;
        current = initial;
      }
    };
  }, [enabled, epoch, userId]);
  return { epoch, userId, ...(enabled && snapshot.epoch === epoch ? { data: snapshot.data, failed: snapshot.failed } : {}) };
}
