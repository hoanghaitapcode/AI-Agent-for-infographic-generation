"use client";

import { useId } from "react";
import { useTranslations } from "next-intl";
import type { CanvasProps } from "./types";
import { updateTextInSpec } from "../adapters/canvasAdapter";

// Keyboard-accessible companion to direct canvas selection and inline editing.
// It emits changes to the same owner and never keeps a second document draft.
export function DocumentInspector({ spec, readOnly, selectedId, onSelectionChange, onChange }: CanvasProps) {
  const t = useTranslations();
  const inputId = useId();
  const selected = spec.elements.find(element => element.id === selectedId);
  return <div className="space-y-3">
    <div className="flex flex-wrap gap-2" aria-label={t("editor.selectLayer")}>
      {spec.elements.map(element => <button key={element.id} type="button"
        aria-pressed={selectedId === element.id} onClick={() => onSelectionChange(element.id)}
        className="rounded border border-input px-3 py-1">
        {element.id}{element.locks.content ? t("editor.locked") : ""}
      </button>)}
    </div>
    {/* Keep the canvas stationary between the first and second selection click. */}
    <div className="min-h-36">
      {selected?.kind === "text" && <div className="space-y-2">
        <label htmlFor={inputId}>{selected.role === "heading" ? t("landing.title") : t("editor.text")}</label>
        <textarea id={inputId} value={selected.text} disabled={readOnly || selected.locks.content}
          rows={3} className="block w-full rounded border border-input bg-background p-3 text-foreground"
          onChange={event => {
            if (readOnly) return;
            const change = updateTextInSpec(spec, selected.id, event.target.value);
            if (change.success) onChange(change.nextSpec);
          }} />
      </div>}
    </div>
    {!spec.elements.length && <p>{t("editor.empty")}</p>}
  </div>;
}
