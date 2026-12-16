"use client";

import { useId, useLayoutEffect, useRef, type PointerEvent } from "react";
import { ImageIcon, LockKeyhole, Plus, Shapes, Type } from "lucide-react";
import { useTranslations } from "next-intl";
import { DocumentPreview } from "@/components/common/DocumentPreview";
import type { DocumentSpec, TextElement } from "../types";
import styles from "../editor.module.css";

const layerIcons = { text: Type, shape: Shapes, image: ImageIcon };

export type CanvasProps = {
  spec: DocumentSpec;
  readOnly: boolean;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onChange: (spec: DocumentSpec) => void;
};

export function PlaceholderCanvas({ spec, readOnly, selectedId, onSelect, onChange }: CanvasProps) {
  const t = useTranslations();
  const selected = spec.elements.find(element => element.id === selectedId);
  const inputId = useId();
  const input = useRef<HTMLTextAreaElement>(null);
  const newLayer = useRef<string>(null);
  const drag = useRef<{ pointerId: number; layerId: string; start: DOMPoint; x: number; y: number } | null>(null);
  const textLayers = spec.elements.filter(element => element.kind === "text");

  useLayoutEffect(() => {
    if (selectedId && newLayer.current === selectedId) {
      input.current?.focus();
      newLayer.current = null;
    }
  }, [selectedId]);

  function canvasPoint(event: PointerEvent<SVGRectElement>) {
    const transform = event.currentTarget.ownerSVGElement?.getScreenCTM();
    return transform && new DOMPoint(event.clientX, event.clientY).matrixTransform(transform.inverse());
  }

  function moveFrame(event: PointerEvent<SVGRectElement>) {
    const gesture = drag.current;
    if (!gesture || gesture.pointerId !== event.pointerId || selected?.id !== gesture.layerId ||
        selected.locks.position || readOnly) return;
    const point = canvasPoint(event);
    if (!point) return;
    const { frame } = selected;
    const x = Math.max(0, Math.min(spec.canvas.width - frame.width, Math.round(gesture.x + point.x - gesture.start.x)));
    const y = Math.max(0, Math.min(spec.canvas.height - frame.height, Math.round(gesture.y + point.y - gesture.start.y)));
    if (x === frame.x && y === frame.y) return;
    onChange({ ...spec, elements: spec.elements.map(element =>
      element.id === selected.id ? { ...element, frame: { ...frame, x, y } } : element) });
  }

  function addText() {
    const { width, height } = spec.canvas;
    const layer: TextElement = {
      kind: "text", id: crypto.randomUUID(), role: "body", text: "",
      frame: { x: width * .08, y: height * Math.min(.08 + textLayers.length * .16, .78), width: width * .84, height: height * .13 },
      locks: { position: false, size: false, content: false },
      style: { fontSize: Math.max(1, Math.round(Math.min(width, height) * .035)), fontWeight: "600", color: "#0F172A", textAlign: "left" },
    };
    newLayer.current = layer.id;
    onChange({ ...spec, elements: [...spec.elements, layer] });
    onSelect(layer.id);
  }

  return <section aria-label={t("editor.canvas")} className={styles.canvas}>
    <header className={styles.canvasHeader}>
      <div><h2>{t("editor.canvas")}</h2><span className="tabular-nums">{spec.canvas.width} × {spec.canvas.height}</span></div>
      <button type="button" className={styles.addText} disabled={readOnly || spec.elements.length >= 500} onClick={addText}>
        <Plus size={16} aria-hidden="true" />{t("editor.addTextLayer")}
      </button>
    </header>
    <p className={styles.canvasHelp}>{t(textLayers.length ? "editor.canvasNotice" : "editor.noTextLayers")}</p>
    {spec.elements.length > 0 && <div className={styles.layers} role="group" aria-label={t("editor.selectLayer")}>
      {spec.elements.map((element, index) => {
        const Icon = layerIcons[element.kind];
        const layerType = element.kind === "text" && element.role === "heading" ? "heading" : element.kind;
        return <button key={element.id} type="button" aria-pressed={selectedId === element.id} onClick={() => onSelect(element.id)}>
          <Icon size={15} aria-hidden="true" />
          <span className={styles.layerLabel}>{t(`editor.layerTypes.${layerType}`, { n: index + 1 })}
            {element.kind === "text" && element.text && <span aria-hidden="true">{element.text}</span>}
          </span>
          {element.locks.content && <><LockKeyhole size={13} aria-hidden="true" /><span className="sr-only">{t("editor.locked")}</span></>}
        </button>;
      })}
    </div>}
    {selected?.kind === "text" && <div className={styles.textEditor}>
      <label htmlFor={inputId}>{selected.role === "heading" ? t("landing.title") : t("editor.text")}</label>
      <textarea ref={input} id={inputId} value={selected.text} disabled={readOnly || selected.locks.content}
        aria-describedby={`${inputId}-help`} rows={3} maxLength={5000}
        onChange={event => {
          const text = event.target.value;
          onChange({ ...spec, elements: spec.elements.map(element =>
            element.id === selected.id && element.kind === "text" ? { ...element, text } : element) });
        }} />
      <p id={`${inputId}-help`} className={styles.canvasHelp}>{t(selected.locks.content ? "editor.lockedTextHelp" : "editor.textFrameHelp")}</p>
    </div>}
    <div className={styles.artboard}>
      <DocumentPreview spec={spec} label={t("editor.preview")} emptyFrameLabel={t("editor.placeholder")}
        selectedId={selectedId} className={styles.document}
        moveHandle={selected && !readOnly && !selected.locks.position ? {
          onPointerDown: event => {
            if (!event.isPrimary || event.button !== 0) return;
            const start = canvasPoint(event);
            if (!start) return;
            event.currentTarget.setPointerCapture(event.pointerId);
            drag.current = { pointerId: event.pointerId, layerId: selected.id, start, x: selected.frame.x, y: selected.frame.y };
          },
          onPointerMove: moveFrame,
          onPointerUp: moveFrame,
          onLostPointerCapture: event => { if (drag.current?.pointerId === event.pointerId) drag.current = null; },
        } : undefined} />
    </div>
  </section>;
}
