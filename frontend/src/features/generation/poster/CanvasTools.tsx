"use client";

import { useRef, useState, type PointerEvent } from "react";
import { BringToFront, Copy, Lock, RotateCw, SendToBack, Trash2, Unlock } from "lucide-react";
import type { DocumentSpec, Frame, TextElement } from "@/features/editor/types";
import styles from "./CanvasTools.module.css";

type Props = {
  spec: DocumentSpec; vi: boolean; disabled: boolean; selectedId: string;
  select: (id: string) => void;
  onChange: (spec: DocumentSpec) => void;
  onGesture: (active: boolean) => void;
  onCommand: (command: "add" | "duplicate" | "delete" | "forward" | "backward" | "lock") => void;
};
type Point = { x: number; y: number };
type Guides = { x?: number; y?: number };
type Drag = {
  pointer: number; start: Point; layer: TextElement; handle: string; moving: boolean;
  targets: { x: number[]; y: number[] };
};

const corners = ["nw", "ne", "sw", "se"];
const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n));
const percent = (n: number, total: number) => 100 * n / total + "%";
const radians = Math.PI / 180;
const anchors = (center: number, size: number) => [center - size / 2, center, center + size / 2];

// Guides follow the visible edges of a rotated layer, not the original frame.
function bounds(f: Frame) {
  const angle = (f.rotation ?? 0) * radians;
  const c = Math.abs(Math.cos(angle)), s = Math.abs(Math.sin(angle));
  return {
    x: f.x + f.width / 2, y: f.y + f.height / 2,
    width: f.width * c + f.height * s, height: f.width * s + f.height * c,
  };
}

function snap(values: number[], targets: number[], tolerance: number) {
  let delta = 0, guide: number | undefined;
  for (const target of targets) for (const value of values) {
    if (Math.abs(target - value) < tolerance) {
      delta = target - value;
      tolerance = Math.abs(delta);
      guide = target;
    }
  }
  return { delta, guide };
}

function move(f: Frame, dx: number, dy: number, page: DocumentSpec["canvas"], drag?: Drag, tolerance = 0) {
  const box = bounds(f);
  function axis(center: number, size: number, limit: number, distance: number, targets: number[] = []) {
    const proposed = center + distance;
    const hit = snap(anchors(proposed, size), targets, tolerance);
    const half = Math.min(size, limit) / 2;
    const next = clamp(proposed + hit.delta, half, limit - half);
    return { shift: next - center, guide: next === proposed + hit.delta ? hit.guide : undefined };
  }
  const x = axis(box.x, box.width, page.width, dx, drag?.targets.x);
  const y = axis(box.y, box.height, page.height, dy, drag?.targets.y);
  return { frame: { ...f, x: f.x + x.shift, y: f.y + y.shift }, guides: { x: x.guide, y: y.guide } };
}

function resize(layer: TextElement, dx: number, dy: number, page: DocumentSpec["canvas"], drag?: Drag, tolerance = 0) {
  const f = layer.frame;
  const handle = drag?.handle ?? "se";
  const sx = handle.endsWith("w") ? -1 : 1, sy = handle.startsWith("n") ? -1 : 1;
  const angle = (f.rotation ?? 0) * radians;
  const c = Math.cos(angle), s = Math.sin(angle);
  const guides: Guides = {};
  if (!angle && drag) {
    const right = f.x + (sx > 0 ? f.width : 0);
    const bottom = f.y + (sy > 0 ? f.height : 0);
    const x = snap([right + dx], drag.targets.x, tolerance);
    const y = snap([bottom + dy], drag.targets.y, tolerance);
    dx += x.delta;
    dy += y.delta;
    if ((f.width + sx * dx) >= 20) guides.x = x.guide;
    if ((f.height + sy * dy) >= 20) guides.y = y.guide;
  }
  // Project pointer movement onto the layer's axes. Translate its center by
  // half the resulting change so the opposite corner remains anchored.
  const width = clamp(f.width + sx * (c * dx + s * dy), 20, sx > 0 ? page.width - f.x : f.x + f.width);
  const height = clamp(f.height + sy * (c * dy - s * dx), 20, sy > 0 ? page.height - f.y : f.y + f.height);
  const dw = (width - f.width) / 2, dh = (height - f.height) / 2;
  const changed = { ...f, width, height };
  if (!layer.locks.position) {
    changed.x += c * sx * dw - s * sy * dh - dw;
    changed.y += s * sx * dw + c * sy * dh - dh;
    return { frame: move(changed, 0, 0, page).frame, guides };
  }
  return { frame: changed, guides };
}

function rotate(f: Frame, start: Point, end: Point, shift: boolean, alt: boolean) {
  const center = bounds(f);
  const angle = (p: Point) => Math.atan2(p.y - center.y, p.x - center.x) / radians;
  const value = (f.rotation ?? 0) + angle(end) - angle(start);
  const step = shift ? 15 : 45;
  const nearest = Math.round(value / step) * step;
  const degrees = shift || (!alt && Math.abs(value - nearest) <= 3) ? nearest : Math.round(value);
  return { frame: { ...f, rotation: ((degrees % 360 + 540) % 360) - 180 }, guides: {} };
}

function point(event: PointerEvent<HTMLButtonElement>, width: number) {
  const rect = event.currentTarget.parentElement!.getBoundingClientRect();
  const scale = width / rect.width;
  return { x: (event.clientX - rect.left) * scale, y: (event.clientY - rect.top) * scale, scale };
}

export function CanvasTools({ vi, spec, disabled, selectedId, select, onChange, onGesture, onCommand }: Props) {
  const { width, height } = spec.canvas;
  const fields = spec.elements.filter((el): el is TextElement => el.kind === "text");
  const index = fields.findIndex(el => el.id === selectedId);
  const selected = fields[index];
  const [dismissed, dismiss] = useState<string | null>(selectedId);
  const [guides, showGuides] = useState<Guides | null>(null);
  const drag = useRef<Drag | null>(null);
  const active = selected && selectedId !== dismissed && !disabled;
  const box = selected && bounds(selected.frame);
  const locked = selected && Object.values(selected.locks).some(Boolean);
  const above = box && box.y - box.height / 2 > height * 0.18;

  function choose(id: string) {
    dismiss(null);
    select(id);
  }
  function update(layer: TextElement, frame: Frame) {
    const f = layer.frame;
    if (f.x === frame.x && f.y === frame.y && f.width === frame.width && f.height === frame.height &&
      (f.rotation ?? 0) === (frame.rotation ?? 0)) return;
    onChange({ ...spec, elements: spec.elements.map(el => el.id === layer.id ? { ...layer, frame } : el) });
  }
  function begin(event: PointerEvent<HTMLButtonElement>, layer: TextElement) {
    if (event.button !== 0 || disabled || drag.current) return;
    choose(layer.id);
    const handle = (event.target as Element).closest("[data-handle]")?.getAttribute("data-handle") ?? "move";
    if (corners.includes(handle) ? layer.locks.size : layer.locks.position) return;
    const targets = { x: anchors(width / 2, width), y: anchors(height / 2, height) };
    for (const el of spec.elements) {
      if (el.id === layer.id || el.frame.opacity === 0) continue;
      const b = bounds(el.frame);
      targets.x.push(...anchors(b.x, b.width));
      targets.y.push(...anchors(b.y, b.height));
    }
    event.currentTarget.setPointerCapture(event.pointerId);
    drag.current = { pointer: event.pointerId, start: point(event, width), layer, handle, targets, moving: false };
  }
  function track(event: PointerEvent<HTMLButtonElement>, layer: TextElement) {
    const d = drag.current;
    if (!d || d.pointer !== event.pointerId || d.layer.id !== layer.id || disabled) return;
    const p = point(event, width);
    const dx = Math.round(p.x - d.start.x), dy = Math.round(p.y - d.start.y);
    if (!d.moving) {
      if (Math.hypot(dx, dy) < p.scale * 2) return;
      onGesture(true);
      d.moving = true;
    }
    const tolerance = event.altKey ? 0 : Math.min(14, p.scale * 4);
    const result = d.handle === "rotate" ? rotate(d.layer.frame, d.start, p, event.shiftKey, event.altKey)
      : d.handle === "move" ? move(d.layer.frame, dx, dy, spec.canvas, d, tolerance)
        : resize(d.layer, dx, dy, spec.canvas, d, tolerance);
    showGuides(result.guides);
    update(layer, result.frame);
  }
  function finish(event: PointerEvent<HTMLButtonElement>) {
    if (drag.current?.pointer !== event.pointerId) return;
    if (drag.current.moving) onGesture(false);
    drag.current = null;
    showGuides(null);
  }

  const commands = [
    ["duplicate", Copy, vi ? "Nhân đôi lớp" : "Duplicate layer", false],
    ["forward", BringToFront, vi ? "Đưa lớp lên một bậc" : "Bring layer forward", locked || index === fields.length - 1],
    ["backward", SendToBack, vi ? "Đưa lớp xuống một bậc" : "Send layer backward", locked || index === 0],
    ["lock", locked ? Unlock : Lock, locked ? (vi ? "Mở khóa lớp" : "Unlock layer") : (vi ? "Khóa lớp" : "Lock layer"), false],
    ["delete", Trash2, vi ? "Xóa lớp" : "Delete layer", locked],
  ] as const;

  return <div className={styles.overlay}
    onPointerDown={event => { if (event.target === event.currentTarget) dismiss(selectedId); }}
    onKeyDown={event => { if (event.key === "Escape") dismiss(selectedId); }}
    onBlur={event => { if (!event.currentTarget.contains(event.relatedTarget)) dismiss(selectedId); }}>
    {fields.map(layer => {
      const { id, frame, locks } = layer;
      const editing = active && id === selectedId;
      return <button key={id} type="button" className={styles.region} disabled={disabled}
        aria-label={layer.text || id} aria-pressed={id === selectedId}
        data-editing={editing || undefined} data-fixed={locks.position || undefined}
        style={{ left: percent(frame.x, width), top: percent(frame.y, height),
          width: percent(frame.width, width), height: percent(frame.height, height), transform: `rotate(${frame.rotation ?? 0}deg)` }}
        onClick={() => choose(id)}
        onPointerDown={event => begin(event, layer)} onPointerMove={event => track(event, layer)}
        onPointerUp={finish} onPointerCancel={finish} onLostPointerCapture={finish}
        onKeyDown={event => {
          if (disabled || event.ctrlKey || event.metaKey || event.altKey) return;
          const dx = Number(event.key === "ArrowRight") - Number(event.key === "ArrowLeft");
          const dy = Number(event.key === "ArrowDown") - Number(event.key === "ArrowUp");
          if (!dx && !dy) return;
          event.preventDefault();
          choose(id);
          if (event.shiftKey ? locks.size : locks.position) return;
          update(layer, event.shiftKey ? resize(layer, dx, dy, spec.canvas).frame : move(frame, dx, dy, spec.canvas).frame);
        }}>
        {editing && !locks.size && corners.map(corner => (!locks.position || corner === "se") &&
          <span key={corner} aria-hidden="true" className={styles.corner} data-handle={corner}
            title={vi ? "Kéo để đổi kích thước" : "Drag to resize"} />)}
        {editing && !locks.position && <span aria-hidden="true" className={styles.rotate} data-handle="rotate"
          data-above={above} title={vi ? "Kéo để xoay" : "Drag to rotate"}><RotateCw size={13} /></span>}
      </button>;
    })}
    {guides?.x !== undefined && <span className={styles.vertical} style={{ left: percent(guides.x, width) }} />}
    {guides?.y !== undefined && <span className={styles.horizontal} style={{ top: percent(guides.y, height) }} />}
    {active && !guides && <div className={styles.tools} role="group" tabIndex={-1} aria-label={vi ? "Thao tác trên lớp chữ" : "Text layer actions"}
      style={{ left: `clamp(min(96px, 50%), ${percent(box.x, width)}, max(50%, 100% - 96px))`,
        top: above ? `max(3px, ${percent(box.y - box.height / 2, height)} - 52px)`
          : `min(100% - 43px, ${percent(box.y + box.height / 2, height)} + 12px)` }}>
      {commands.map(([command, Icon, label, unavailable]) =>
        <button type="button" key={command} title={label} aria-label={label} data-command={command}
          disabled={unavailable} onClick={event => {
            // Moving to the first or last position disables the focused button.
            // Keep focus in the toolbar so the next action stays available.
            if (command === "forward" || command === "backward") {
              event.currentTarget.parentElement?.focus({ preventScroll: true });
            }
            onCommand(command);
          }}><Icon size={16} aria-hidden="true" /></button>)}
    </div>}
  </div>;
}
