import type { Frame } from "@/features/editor/types";
import { zones, type PosterInput } from "./layout";

// Look for a painted label around each intended copy position. Average
// small tiles so paper grain and JPEG noise don't split a single panel.
export type Panel = Frame & { luminance: number };
export function findPanels(input: PosterInput, image: ImageData) {
  const { data, width, height } = image;
  const tile = 4;
  const cols = Math.floor(width / tile);
  const rows = Math.floor(height / tile);
  const pixels = new Uint8Array(cols * rows * 3);
  for (let y = 0; y < rows; y++) {
    for (let x = 0; x < cols; x++) {
      for (let c = 0; c < 3; c++) {
        let sum = 0;
        for (let j = 0; j < tile; j++) for (let i = 0; i < tile; i++) {
          sum += data[((y * tile + j) * width + x * tile + i) * 4 + c];
        }
        pixels[(y * cols + x) * 3 + c] = sum / (tile * tile);
      }
    }
  }

  function detect(anchor: Frame): Panel | undefined {
    const cx = Math.floor((anchor.x + anchor.width / 2) * cols / 1080);
    const cy = Math.floor((anchor.y + anchor.height / 2) * rows / 1350);
    const seed = (cy * cols + cx) * 3;
    const matches = (x: number, y: number) => {
      const p = (y * cols + x) * 3;
      return Math.abs(pixels[p] - pixels[seed]) + Math.abs(pixels[p+1] - pixels[seed+1]) +
        Math.abs(pixels[p+2] - pixels[seed+2]) < 43;
    };
    function reach(dx: number, dy: number) {
      for (let n = 1; ; n++) {
        const x = cx + dx * n, y = cy + dy * n;
        if (x < 1 || y < 1 || x >= cols - 1 || y >= rows - 1) return -1;
        const count = Number(matches(x, y)) + Number(matches(x + dy, y + dx)) + Number(matches(x - dy, y - dx));
        if (count < 2) return n - 1;
      }
    }
    const left = reach(-1, 0), right = reach(1, 0), top = reach(0, -1), bottom = reach(0, 1);
    // An unbounded flat background is not an individual label.
    if (Math.min(left, right, top, bottom) < 2) return;
    const w = left + right + 1, h = top + bottom + 1;
    const sx = 1080 / cols, sy = 1350 / rows;
    if (w * sx < Math.max(280, anchor.width * 0.6) || h * sy < 105 || h * sy > anchor.height * 1.5) return;
    let same = 0;
    for (let y = cy - top; y <= cy + bottom; y++) {
      for (let x = cx - left; x <= cx + right; x++) if (matches(x, y)) same++;
    }
    if (same < w * h * 0.82) return;
    return { x: Math.round((cx - left) * sx), y: Math.round((cy - top) * sy),
      width: Math.floor(w * sx), height: Math.floor(h * sy), luminance: luminance(pixels.slice(seed, seed + 3)) };
  }
  const layout = zones(input);
  const panels = [layout.title, ...layout.rows.map(row => row.copy)].map(detect);
  return panels.filter(Boolean).length >= 2 ? panels : [];
}

function luminance(rgb: Uint8Array) {
  return rgb.reduce((total, value, i) => {
    const c = value / 255;
    return total + [0.2126, 0.7152, 0.0722][i] * (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
  }, 0);
}

export function readableInk(hex: string, panel: Panel) {
  const ink = luminance(Uint8Array.from(hex.slice(1).match(/../g)!, v => parseInt(v, 16)));
  const bg = panel.luminance;
  if ((Math.max(ink, bg) + 0.05) / (Math.min(ink, bg) + 0.05) >= 4.5) return hex;
  return bg > 0.18 ? "#101C16" : "#FFFFFF";
}
