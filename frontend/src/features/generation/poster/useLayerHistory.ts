"use client";

import { useCallback, useLayoutEffect, useRef, useState } from "react";
import type { DocumentSpec } from "@/features/editor/types";

const maxEdits = 50;
const typingPause = 750;

// A text-only edit replaces one element and shares the untouched style,
// frame and locks. A move, format change or reorder always starts a new step.
function typingTarget(before: DocumentSpec, after: DocumentSpec) {
  if (before.elements.length !== after.elements.length || before.theme !== after.theme || before.canvas !== after.canvas) return;
  let target: string | undefined;
  for (let i = 0; i < before.elements.length; i++) {
    const a = before.elements[i];
    const b = after.elements[i];
    if (a === b) continue;
    if (target || a.kind !== "text" || b.kind !== "text" || a.id !== b.id || a.text === b.text ||
      a.frame !== b.frame || a.role !== b.role || a.style !== b.style || a.locks !== b.locks) return;
    target = a.id;
  }
  return target;
}

type History = {
  present: DocumentSpec;
  past: DocumentSpec[];
  future: DocumentSpec[];
  drag?: "started" | "moving";
  typing?: { id: string; time: number };
};

function empty(present: DocumentSpec): History {
  return { present, past: [], future: [] };
}

export function useLayerHistory(spec: DocumentSpec, onChange: (spec: DocumentSpec) => void) {
  // Event handlers can run several times before React commits a new draft.
  // Keep their cursor synchronous and only expose button state to the render.
  const history = useRef(empty(spec));
  const [buttons, setButtons] = useState({ present: spec, undo: false, redo: false });
  const clear = useCallback(() => {
    history.current = empty(history.current.present);
    setButtons({ present: history.current.present, undo: false, redo: false });
  }, []);

  useLayoutEffect(() => {
    if (history.current.present !== spec) history.current = empty(spec);
  }, [spec]);

  function publish(next: DocumentSpec) {
    const h = history.current;
    h.present = next;
    setButtons({ present: next, undo: h.past.length > 0, redo: h.future.length > 0 });
    onChange(next);
  }

  function change(next: DocumentSpec) {
    const h = history.current;
    if (next === h.present || next.documentId !== h.present.documentId || next.revision !== h.present.revision) return;
    const id = h.drag ? undefined : typingTarget(h.present, next);
    const time = Date.now();
    const typing = id && h.typing?.id === id && time - h.typing.time < typingPause;
    if (h.drag !== "moving" && !typing) {
      h.past.push(h.present);
      if (h.past.length > maxEdits) h.past.shift();
    }
    if (h.drag) h.drag = "moving";
    h.typing = id ? { id, time } : undefined;
    h.future = [];
    publish(next);
  }

  function gesture(active: boolean) {
    const h = history.current;
    h.drag = active ? "started" : undefined;
    h.typing = undefined;
  }

  function step(undo: boolean) {
    const h = history.current;
    const next = (undo ? h.past : h.future).pop();
    if (!next) return;
    gesture(false);
    (undo ? h.future : h.past).push(h.present);
    publish(next);
  }

  return {
    change, gesture, undo: () => step(true), redo: () => step(false), clear,
    canUndo: buttons.present === spec && buttons.undo,
    canRedo: buttons.present === spec && buttons.redo,
  };
}
