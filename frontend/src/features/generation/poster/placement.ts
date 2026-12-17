import type { DocumentSpec, Frame } from "@/features/editor/types";
import { zones, type PosterInput } from "./layout";

// A model can underestimate vertical distances on a thumbnail. Check its
// placement against the actual background before using the reserved copy
// area as a fallback. Never move a block across another block.
export function avoidArtwork(spec: DocumentSpec, input: PosterInput, pixels: ImageData): DocumentSpec {
  const { width, height, data } = pixels;
  const sx = width / spec.canvas.width;
  const sy = height / spec.canvas.height;
  function detail(frame: Frame) {
    let edges = 0;
    const endX = Math.min(width - 1, (frame.x + frame.width) * sx);
    const endY = Math.min(height - 1, (frame.y + frame.height) * sy);
    for (let y = Math.floor(frame.y * sy); y < endY; y += 2) {
      for (let x = Math.floor(frame.x * sx); x < endX; x += 2) {
        const i = (y * width + x) * 4;
        // Ignore subtle watercolor texture, retain contours and fine lines.
        for (let c = i; c < i + 3; c++) {
          if (Math.abs(data[c] - data[c + 4]) > 22 || Math.abs(data[c] - data[c + width * 4]) > 22) {
            edges++;
            break;
          }
        }
      }
    }
    return edges;
  }
  const { title, rows } = zones(input);
  const anchors = [title, ...rows.map(row => row.copy)];
  const elements = [...spec.elements];
  const cards = elements.flatMap((el, i) => el.kind === "shape" ? [i] : []);
  if (cards.length !== anchors.length) return spec;
  // Start from the bottom to free space for subsequent corrections above.
  for (let n = cards.length - 1; n >= 0; n--) {
    const start = cards[n];
    const frame = elements[start].frame;
    const { width: w, height: h } = frame;
    const original = detail(frame);
    if (original < Math.max(12, w * h * sx * sy * 0.003)) continue;
    const anchor = anchors[n];
    let best = frame;
    let score = original * 0.4;
    for (const dy of [0, -32, 32, -64, 64]) {
      for (const dx of [0, -32, 32]) {
        const x = Math.round(anchor.x + (anchor.width - w) / 2 + dx);
        const y = Math.round(anchor.y + (anchor.height - h) / 2 + dy);
        if (x < 0 || y < 0 || x + w > spec.canvas.width || y + h > spec.canvas.height) continue;
        if (cards.some(i => {
          const other = elements[i].frame;
          return i !== start && x < other.x + other.width && x + w > other.x &&
            y < other.y + other.height && y + h > other.y;
        })) continue;
        const candidate = { ...frame, x, y };
        const cost = detail(candidate) + original * (Math.abs(dx) + Math.abs(dy)) / 500;
        if (cost < score) { best = candidate; score = cost; }
      }
    }
    if (best === frame) continue;
    for (let i = start; i < (cards[n + 1] ?? elements.length); i++) {
      const el = elements[i];
      elements[i] = { ...el, frame: { ...el.frame, x: el.frame.x + best.x - frame.x, y: el.frame.y + best.y - frame.y } };
    }
  }
  return { ...spec, elements };
}
