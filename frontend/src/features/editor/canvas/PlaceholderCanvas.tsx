"use client";

import { useTranslations } from "next-intl";

import type { DocumentSpec } from "../types";
import { useId } from "react";

export type CanvasProps = {
  spec: DocumentSpec;
  readOnly: boolean;
  selectedId: string | null;
  onSelect: (id: string) => void;
  onChange: (spec: DocumentSpec) => void;
};

// Replaceable TV1 canvas boundary. No Fabric JSON or independent document store.
export function PlaceholderCanvas({ spec, readOnly, selectedId, onSelect, onChange }: CanvasProps) {
  const t = useTranslations();
  const selected = spec.elements.find((element) => element.id === selectedId);
  const inputId = useId();
  return <section aria-label={t("editor.canvas")} className="space-y-4">
    <p className="text-sm text-warning">{t("editor.canvasNotice")}</p>
    <div className="flex flex-wrap gap-2" aria-label={t("editor.selectLayer")}>
      {spec.elements.map((element) => <button key={element.id} type="button" disabled={readOnly}
        aria-pressed={selectedId === element.id} onClick={() => onSelect(element.id)}
        className="rounded border border-input px-3 py-1 disabled:opacity-50">
        {element.id}{element.locks.content ? t("editor.locked") : ""}
      </button>)}
    </div>
    {selected?.kind === "text" && <div className="block space-y-2">
      <label htmlFor={inputId}>{selected.role === "heading" ? t("landing.title") : t("editor.text")}</label>
      <textarea id={inputId} value={selected.text} disabled={readOnly || selected.locks.content}
        className="block w-full rounded border border-input bg-background p-3 text-foreground" rows={3}
        onChange={(event) => onChange({ ...spec, elements: spec.elements.map((element) =>
          element.id === selected.id && element.kind === "text" ? { ...element, text: event.target.value } : element) })} />
    </div>}
    {!spec.elements.length && <p>{t("editor.empty")}</p>}
    <svg role="img" aria-label={t("editor.preview")} viewBox={`0 0 ${spec.canvas.width} ${spec.canvas.height}`}
      className="mx-auto w-full max-w-xl border border-border shadow-sm" style={{ backgroundColor: spec.canvas.backgroundColor }}>
      {spec.elements.map((element) => {
        const { x, y, width, height, rotation = 0, opacity = 1 } = element.frame;
        return <g key={element.id} opacity={opacity} transform={`rotate(${rotation} ${x + width / 2} ${y + height / 2})`}>
          {element.kind === "shape" && (element.shapeType === "ellipse"
            ? <ellipse cx={x + width / 2} cy={y + height / 2} rx={width / 2} ry={height / 2} fill={element.style.fill} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />
            : element.shapeType === "line"
              ? <line x1={x} y1={y} x2={x + width} y2={y + height} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />
              : <rect x={x} y={y} width={width} height={height} rx={element.style.cornerRadius ?? 0} fill={element.style.fill} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />)}
          {element.kind === "text" && <foreignObject x={x} y={y} width={width} height={height}>
            <div style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontFamily: `${spec.theme.fontFamily}, sans-serif`,
              fontSize: element.style.fontSize, fontWeight: element.style.fontWeight,
              color: element.style.color, textAlign: element.style.textAlign }}>{element.text}</div>
          </foreignObject>}
          {element.kind === "image" && (element.assetId
            ? <image data-asset-id={element.assetId} aria-label={element.altText} href={`/api/v1/assets/${encodeURIComponent(element.assetId)}`} x={x} y={y} width={width} height={height}
              preserveAspectRatio={element.fit === "fill" ? "none" : element.fit === "cover" ? "xMidYMid slice" : "xMidYMid meet"} />
            : <><rect x={x} y={y} width={width} height={height} fill="#E2E8F0" />
              <text x={x + 10} y={y + 30} fontSize={18} fill="#475569">{t("editor.placeholder")}</text></>)}
        </g>;
      })}
    </svg>
  </section>;
}
