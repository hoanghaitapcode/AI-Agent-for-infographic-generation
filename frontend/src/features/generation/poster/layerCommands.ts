import type { DocumentElement, DocumentSpec, TextElement } from "@/features/editor/types";

export type LayerCommand = "add" | "duplicate" | "delete" | "forward" | "backward" | "lock";

const locked = ({ locks }: DocumentElement) => locks.content || locks.position || locks.size;

function offset(start: number, extent: number, limit: number) {
  const proposed = start + extent + 24 <= limit ? start + 24 : start - 24;
  return Math.max(0, Math.min(proposed, limit - extent));
}

function newText(spec: DocumentSpec, vi: boolean, source?: TextElement): TextElement {
  const { width, height } = spec.canvas;
  const ids = new Set(spec.elements.map(el => el.id));
  let n = 1;
  while (ids.has(`poster-custom-${n}`)) n++;
  const id = `poster-custom-${n}`;
  const locks = { position: false, size: false, content: false };
  if (source) {
    const f = source.frame;
    const x = offset(f.x, f.width, width);
    const y = offset(f.y, f.height, height);
    return { ...source, id, locks, frame: { ...f, x, y }, style: { ...source.style } };
  }
  const first = spec.elements.find(el => el.kind === "text");
  const color = first?.style.color ?? (spec.canvas.backgroundColor.toLowerCase() === "#102734" ? "#FFF8E9" : "#152F35");
  const inset = ((n - 1) % 6) * 0.03;
  return {
    kind: "text", id, locks, role: "body", text: vi ? "Văn bản mới" : "New text",
    frame: { x: width * (0.25 + inset), y: height * (0.45 + inset), width: width * 0.5, height: height * 0.1 },
    style: { fontSize: 42, fontWeight: "600", textAlign: "center", color },
  };
}

export function editLayer(spec: DocumentSpec, selectedId: string, command: LayerCommand, vi: boolean) {
  const unchanged = { spec, selectedId };
  const index = spec.elements.findIndex(el => el.id === selectedId);
  const target = spec.elements[index];
  if (command === "add" || command === "duplicate") {
    if (spec.elements.length >= 500) return unchanged;
    if (command === "duplicate" && target?.kind !== "text") return unchanged;
    const layer = newText(spec, vi, command === "duplicate" && target.kind === "text" ? target : undefined);
    return { spec: { ...spec, elements: [...spec.elements, layer] }, selectedId: layer.id };
  }
  if (target?.kind !== "text") return unchanged;
  const elements = spec.elements.slice();
  if (command === "lock") {
    const lock = !locked(target);
    elements[index] = { ...target, locks: { content: lock, position: lock, size: lock } };
  } else if (locked(target)) {
    return unchanged;
  } else if (command === "delete") {
    // Document saves require every locked element to retain its absolute index.
    if (elements.slice(index + 1).some(locked)) return unchanged;
    elements.splice(index, 1);
    selectedId = elements.slice(index).find(el => el.kind === "text")?.id
      ?? elements.findLast(el => el.kind === "text")?.id ?? "";
  } else {
    // Exchange text slots only. Art and paper layers keep their original order.
    const step = command === "forward" ? 1 : -1;
    let to = index + step;
    while (elements[to] && elements[to].kind !== "text") to += step;
    if (!elements[to] || locked(elements[to])) return unchanged;
    elements[index] = elements[to];
    elements[to] = target;
  }
  return { spec: { ...spec, elements }, selectedId };
}
