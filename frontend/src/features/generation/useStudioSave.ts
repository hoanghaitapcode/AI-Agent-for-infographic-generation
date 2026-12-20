import { useEffect, useLayoutEffect, useMemo, useSyncExternalStore } from "react";
import { promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import type { ImageDraft } from "./layoutPrompt";

type Write = (draft: ImageDraft) => Promise<ImageDraft>;

function equal(a: ImageDraft, b: ImageDraft) {
  return a.prompt === b.prompt && (a.styleId || "") === (b.styleId || "") &&
    (a.layoutId || "") === (b.layoutId || "") && (a.variantId || "") === (b.variantId || "");
}

function saveQueue(initial: ImageDraft, write?: Write) {
  let latest = initial;
  let state = { ack: initial as ImageDraft | null, saving: false, failed: false };
  const listeners = new Set<() => void>();
  let pending: Promise<boolean> | undefined;

  function publish(ack: ImageDraft | null, saving: boolean, failed = false) {
    state = { ack, saving, failed };
    listeners.forEach(listener => listener());
  }

  function flush(): Promise<boolean> {
    if (pending) return pending;
    if (!write || (state.ack && equal(state.ack, latest))) return Promise.resolve(true);
    if (promptLength(latest.prompt) > PROMPT_MAX_LENGTH) return Promise.resolve(false);
    publish(state.ack, true);
    pending = Promise.resolve().then(async () => {
      // Recheck against each ACK, even if undo made the UI look clean mid-write.
      while (!state.ack || !equal(state.ack, latest)) {
        if (promptLength(latest.prompt) > PROMPT_MAX_LENGTH) return false;
        const sent = latest;
        const ack = await write(sent);
        if (!equal(ack, sent)) throw new Error("Unexpected artifact ACK");
        publish(ack, true);
      }
      return true;
    }).catch(() => {
      // The server may have committed the PATCH even if its response was lost.
      publish(null, false, true);
      return false;
    }).finally(() => {
      pending = undefined;
      if (state.saving) publish(state.ack, false);
    });
    return pending;
  }

  return {
    subscribe(listener: () => void) { listeners.add(listener); return () => { listeners.delete(listener); }; },
    snapshot: () => state,
    update(value: ImageDraft) { latest = value; },
    flush,
  };
}

export function useStudioSave(value: ImageDraft, initial: ImageDraft, write?: Write) {
  const queue = useMemo(() => saveQueue(initial, write), [initial, write]);
  const state = useSyncExternalStore(queue.subscribe, queue.snapshot, queue.snapshot);
  const changed = Boolean(write && (!state.ack || !equal(value, state.ack)));
  useLayoutEffect(() => queue.update(value), [queue, value]);
  useEffect(() => {
    if (!changed) return;
    const timer = setTimeout(() => void queue.flush(), 2000);
    return () => clearTimeout(timer);
  }, [queue, value, changed]);
  return { dirty: changed || state.saving, savingPrompt: state.saving, draftError: changed && state.failed, flush: queue.flush };
}
