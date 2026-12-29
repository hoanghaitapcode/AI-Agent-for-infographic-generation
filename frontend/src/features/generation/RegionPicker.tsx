import { useId, useRef, useState, type PointerEvent } from "react";
import { useTranslations } from "next-intl";
import { Circle, Lasso, RectangleHorizontal, Square } from "lucide-react";
import type { EditRegion, RegionPoint, RegionShape } from "@/features/images/api";
import styles from "./generation.module.css";

const clamp = (n: number, min = 0, max = 10000) => Math.min(max, Math.max(min, n));

const tools = [
  ["rectangle", RectangleHorizontal], ["square", Square], ["circle", Circle],
  ["ellipse", Circle], ["freehand", Lasso],
] as const;

function trace(points: RegionPoint[]): EditRegion {
  const xs = points.map(p => p.x), ys = points.map(p => p.y);
  return { shape: "freehand", points, left: Math.min(...xs), top: Math.min(...ys),
    right: Math.max(...xs), bottom: Math.max(...ys) };
}

function shapeBox(shape: RegionShape, a: RegionPoint, b: RegionPoint, ratio: number): EditRegion {
  let { x, y } = b;
  if (shape === "circle" || shape === "square") {
    const side = Math.min(Math.abs(x - a.x) * ratio, Math.abs(y - a.y));
    x = a.x + Math.sign(x - a.x) * Math.round(side / ratio);
    y = a.y + Math.sign(y - a.y) * Math.round(side);
  }
  return { ...(shape === "rectangle" ? {} : { shape }), left: Math.min(x, a.x), top: Math.min(y, a.y),
    right: Math.max(x, a.x), bottom: Math.max(y, a.y) };
}

function outline(r: EditRegion) {
  const { left, top, right, bottom, shape, points } = r;
  if (shape === "freehand" && points?.length) return "M" + points.map(p => p.x + " " + p.y).join("L") + "Z";
  if (shape === "circle" || shape === "ellipse") {
    const y = (top + bottom) / 2;
    const arc = "a" + (right - left) / 2 + " " + (bottom - top) / 2 + " 0 1 0 ";
    return "M" + left + " " + y + arc + (right - left) + " 0" + arc + (left - right) + " 0Z";
  }
  return "M" + left + " " + top + "H" + right + "V" + bottom + "H" + left + "Z";
}

function point(event: PointerEvent<HTMLButtonElement>) {
  const box = event.currentTarget.getBoundingClientRect();
  return {
    x: clamp(Math.round((event.clientX - box.left) * 10000 / box.width)),
    y: clamp(Math.round((event.clientY - box.top) * 10000 / box.height)),
  };
}

export function RegionPicker({ url, value: group, onChange: save, disabled, onRatio, onRemove }: {
  url: string;
  value?: EditRegion;
  onRatio?: (ratio: number) => void;
  onRemove?: (index: number) => void;
  onChange: (value: EditRegion | null) => void;
  disabled: boolean;
}) {
  const t = useTranslations("generation.imageEdit");
  const maskId = useId();
  const regions: EditRegion[] = [];
  if (group) {
    const { additional = [], ...first } = group;
    regions.push(first, ...additional);
  }
  const value = regions.at(-1);
  const full = regions.length >= 8;
  function commit(items: EditRegion[]) {
    const [first, ...additional] = items;
    save(!first ? null : additional.length ? { ...first, additional } : first);
  }
  function onChange(next: EditRegion | null) {
    if (!next) save(null);
    else commit([...regions.slice(0, -1), next]);
  }
  const [tool, setTool] = useState<RegionShape>(value?.shape ?? "rectangle");
  const start = useRef<{ points: RegionPoint[]; id: number } | null>(null);
  const [draft, setDraft] = useState<EditRegion>();
  const [failed, setFailed] = useState(false);
  const selections = draft ? [...regions, draft] : regions;

  function drag(event: PointerEvent<HTMLButtonElement>, finish = false) {
    const origin = start.current;
    if (!origin || origin.id !== event.pointerId || disabled) return;
    const p = point(event);
    const box = event.currentTarget.getBoundingClientRect();
    let next: EditRegion;
    if (tool === "freehand") {
      const last = origin.points[origin.points.length - 1];
      if (finish || Math.hypot((p.x - last.x) * box.width, (p.y - last.y) * box.height) >= 15000) {
        if (origin.points.length >= 512) origin.points = origin.points.filter((_, i) => i % 2 === 0);
        origin.points.push(p);
      }
      next = trace([...origin.points]);
    } else next = shapeBox(tool, origin.points[0], p, box.width / box.height);
    if (!finish) return setDraft(next);
    cancel();
    if (next.points && !next.points.some(p => {
      const [a, b] = next.points!;
      return (p.x - a.x) * (b.y - a.y) !== (p.y - a.y) * (b.x - a.x);
    })) return;
    if (next.right > next.left && next.bottom > next.top) commit([...regions, next]);
  }

  function cancel() {
    start.current = null;
    setDraft(undefined);
  }

  return <div className={styles.regionPicker}>
    <div role="group" aria-label={t("shapeLabel")} className={styles.regionTools}>
      {tools.map(([name, Icon]) => <button key={name} type="button" disabled={disabled}
        aria-pressed={tool === name} onClick={() => setTool(name)}>
        <Icon aria-hidden size={18} style={name === "ellipse" ? { transform: "scaleY(.65)" } : undefined} />
        {t(name)}
      </button>)}
    </div>
    <p className={styles.fieldHelp} id="region-help">{t(full ? "areaLimit" : "regionHelp")} {!full && tool === "freehand" && t("traceHelp")} <span className="sr-only">{t("regionKeys")}</span></p>
    {failed ? <p role="alert">{t("regionError")}</p> :
      <button type="button" className={styles.regionCanvas} disabled={disabled} aria-describedby="region-help"
        onPointerDown={event => {
          if (full || event.button !== 0 || start.current) return;
          event.currentTarget.setPointerCapture(event.pointerId);
          start.current = { points: [point(event)], id: event.pointerId };
        }}
        onPointerMove={event => drag(event)} onPointerUp={event => drag(event, true)}
        onLostPointerCapture={cancel} onPointerCancel={cancel}
        onClick={event => {
          if (event.detail !== 0 || full) return;
          const { width, height } = event.currentTarget.getBoundingClientRect();
          const ratio = width / height;
          const fixed = tool === "circle" || tool === "square";
          const x = fixed ? Math.round(2500 / Math.max(1, ratio)) : 2500;
          const y = fixed ? Math.round(2500 * Math.min(1, ratio)) : 2500;
          commit([...regions, tool === "freehand" ? trace([{ x: 5000, y: 2500 }, { x: 7500, y: 7500 }, { x: 2500, y: 7500 }])
            : shapeBox(tool, { x: 5000 - x, y: 5000 - y }, { x: 5000 + x, y: 5000 + y }, ratio)]);
        }}
        onKeyDown={event => {
          if (event.key === "Escape") { cancel(); onChange(null); return; }
          if (!value || !event.key.startsWith("Arrow")) return;
          event.preventDefault();
          const { left, top, right, bottom } = value;
          const dx = event.key === "ArrowLeft" ? -100 : event.key === "ArrowRight" ? 100 : 0;
          const dy = event.key === "ArrowUp" ? -100 : event.key === "ArrowDown" ? 100 : 0;
          const x = clamp(dx, -left, 10000 - right);
          const y = clamp(dy, -top, 10000 - bottom);
          if (!event.shiftKey) {
            onChange(value.points ? trace(value.points.map(p => ({ x: p.x + x, y: p.y + y })))
              : { ...value, left: left + x, top: top + y, right: right + x, bottom: bottom + y });
            return;
          }
          const { width, height } = event.currentTarget.getBoundingClientRect();
          const ratio = width / height;
          const fixed = value.shape === "circle" || value.shape === "square";
          const endX = clamp(right + (fixed ? dx || Math.round(dy / ratio) : dx), left + 1);
          const endY = clamp(bottom + (fixed ? dy || Math.round(dx * ratio) : dy), top + 1);
          const resized = shapeBox(value.shape ?? "rectangle", { x: left, y: top }, { x: endX, y: endY }, ratio);
          if (resized.right <= left || resized.bottom <= top) return;
          onChange(value.points ? trace(value.points.map(p => ({
            x: left + Math.round((p.x - left) * (endX - left) / (right - left)),
            y: top + Math.round((p.y - top) * (endY - top) / (bottom - top)),
          }))) : resized);
        }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={url} onLoad={event => onRatio?.(event.currentTarget.naturalWidth / event.currentTarget.naturalHeight)} alt={t("regionAlt")} draggable={false} onError={() => setFailed(true)} />
        {selections.length > 0 && <svg viewBox="0 0 10000 10000" preserveAspectRatio="none" aria-hidden>
          <defs><mask id={maskId} maskUnits="userSpaceOnUse" x="0" y="0" width="10000" height="10000">
            <rect width="10000" height="10000" fill="white" />
            {selections.map((r, i) => <path key={i} d={outline(r)} fillRule="evenodd" fill="black" />)}
          </mask></defs>
          <rect width="10000" height="10000" fill="rgb(15 23 42 / 44%)" mask={"url(#" + maskId + ")"} />
          {selections.map((r, i) => <g key={i}>
            <path d={outline(r)} fill="none" stroke="#0369a1" strokeWidth="3" vectorEffect="non-scaling-stroke" />
            <path d={outline(r)} fill="none" stroke="white" strokeWidth="2" strokeDasharray="6 4" vectorEffect="non-scaling-stroke" />
          </g>)}
        </svg>}
        {selections.map((r, i) => <span aria-hidden key={i} className={styles.regionNumber}
          style={{ left: Math.min(94, r.left / 100) + "%", top: Math.min(90, r.top / 100) + "%" }}>{i + 1}</span>)}
      </button>}
    {value && <div className={styles.regionTools}>
      {regions.map((r, i) => <button key={i} type="button" disabled={disabled}
        aria-label={t("removeArea", { n: i + 1 })} onClick={() => { onRemove?.(i); commit(regions.filter((_, j) => i !== j)); }}>
        {i + 1} · {t(r.shape ?? "rectangle")} ×
      </button>)}
    </div>}
    {value && <button type="button" className="text-xs underline" disabled={disabled} onClick={() => onChange(null)}>{t("clearRegion")}</button>}
  </div>;
}
