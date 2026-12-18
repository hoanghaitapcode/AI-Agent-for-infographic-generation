import { textStyle, wrapText } from "@/features/editor/canvas/textLayout";
import type { DocumentElement, DocumentSpec, Frame, TextElement } from "@/features/editor/types";
import { readableInk, type Panel } from "./panels";
import { customLayers, inputFromSpec } from "./model";

type Block = {
  x: number; y: number; width: number; padding: number; gap: number;
  headingSize: number; bodySize: number; align: TextElement["style"]["textAlign"];
  flow: "stack" | "inline"; ink: string; paper: string; opacity: number; radius: number;
};

export type Composition = {
  font: "Arial" | "Georgia" | "Trebuchet MS";
  accent: string;
  title: Block;
  sections: Block[];
};

function check(valid: unknown): asserts valid {
  if (!valid) throw new Error("invalid_composition");
}

function color(value: unknown) {
  return typeof value === "string" && /^#[0-9a-f]{6}$/i.test(value);
}

function integer(n: number, min: number, max: number) {
  return Number.isInteger(n) && min <= n && n <= max;
}

// Rebuild only allowed fields. The model never supplies HTML, CSS or copy.
function readBlock(value: unknown, title = false): Block {
  check(value && typeof value === "object");
  const { x, y, width, padding, gap, headingSize, bodySize, align, flow, ink, paper, opacity, radius } = value as Block;
  check(integer(width, 240, 1080) && integer(x, 0, 1080 - width) &&
    integer(padding, 0, 60) && integer(gap, 0, 48) && integer(radius, 0, 80) &&
    integer(headingSize, title ? 24 : 22, title ? 120 : 72) && integer(bodySize, 16, 48) &&
    integer(y, 0, 1350 - padding * 2 - headingSize * 1.25) &&
    Number.isFinite(opacity) && opacity >= 0 && opacity <= 1 &&
    ["left", "center", "right"].includes(align) && ["stack", "inline"].includes(flow) &&
    color(paper) && color(ink));
  return { x, y, width, padding, gap, headingSize, bodySize, align, flow, ink, paper, opacity, radius };
}

export function readComposition(value: unknown): Composition {
  check(value && typeof value === "object");
  const { font, accent, title, sections } = value as Composition;
  check(["Arial", "Georgia", "Trebuchet MS"].includes(font) && color(accent) &&
    Array.isArray(sections) && sections.length >= 2 && sections.length <= 4);
  return { font, accent, title: readBlock(title, true), sections: sections.map(section => readBlock(section)) };
}

// Read the same line wrapping as the HTML snapshot, with enough space to
// switch back to Canvas after saving (Canvas has different line breaks).
function fitCard(host: ShadowRoot, block: Block, maxHeight: number, layers: TextElement[],
  composition: Composition, context: CanvasRenderingContext2D | null) {
  const card = document.createElement("div");
  const head = document.createElement("div");
  const inline = block.flow === "inline" && layers.length > 1;
  Object.assign(card.style, {
    display: "grid", boxSizing: "border-box", width: block.width + "px", padding: block.padding + "px",
    gap: block.gap + "px", alignItems: "start",
    gridTemplateColumns: inline ? "minmax(0, 2fr) minmax(0, 3fr)" : "minmax(0, 1fr)",
  });
  head.style.cssText = "display:flex;align-items:flex-start;min-width:0;column-gap:14px";
  card.append(head);
  const fields = layers.map(layer => {
    const node = document.createElement("div");
    const heading = layer.role === "heading";
    const step = layer.role === "label";
    const body = layer.role === "body";
    // Start at a readable scale for a 1080px poster. The fit pass below
    // can still reduce dense cards when the available space requires it.
    const headingSize = Math.max(layers.length === 1 ? 56 : 42, block.headingSize);
    const requested = body ? Math.max(30, block.bodySize) : step ? Math.min(42, headingSize) : headingSize;
    node.textContent = layer.text;
    Object.assign(node.style, {
      flex: step ? "0 0 60px" : "1 1 0", minWidth: "0", whiteSpace: "pre-wrap", overflowWrap: "anywhere",
      letterSpacing: heading ? "-0.025em" : "normal", textAlign: block.align,
    });
    node.style.setProperty("text-wrap-style", heading ? "balance" : "pretty");
    (body ? card : head).append(node);
    const style: TextElement["style"] = {
      fontSize: requested, fontWeight: body ? "400" : "700",
      color: step ? composition.accent : block.ink, textAlign: block.align,
    };
    return { node, element: { ...layer, style }, requested, min: body ? 16 : layers.length === 1 ? 24 : 22 };
  });
  host.replaceChildren(card);
  const widths = fields.map(({ node }) => node.getBoundingClientRect().width);
  if (widths.some(width => !(width > 0))) throw new Error("text_overflow");

  for (let percent = 100; percent >= 0; percent -= 5) {
    fields.forEach(({ node, element, requested, min }, i) => {
      element.style.fontSize = Math.max(min, Math.round(requested * percent / 100));
      const { font, fontSize, fontWeight, fontFamily, lineHeight } = textStyle(element, composition.font);
      let lines = 1;
      if (context) {
        context.font = font;
        lines = wrapText(element.text, widths[i], value => context.measureText(value).width).length;
      }
      Object.assign(node.style, {
        fontFamily, fontWeight, fontSize: fontSize + "px", lineHeight: lineHeight + "px",
        minHeight: lines * lineHeight + "px",
      });
    });
    const bounds = card.getBoundingClientRect();
    if (bounds.height > maxHeight || fields.some(({ node }) => node.scrollWidth > node.clientWidth + 1)) {
      if (fields.every(({ element, min }) => element.style.fontSize === min)) break;
      continue;
    }
    const frame: Frame = { x: block.x, y: block.y, width: block.width, height: bounds.height, opacity: block.opacity };
    const texts = fields.map(({ node, element }) => {
      const { left, top, width, height } = node.getBoundingClientRect();
      const x = block.x + left - bounds.left;
      const y = block.y + top - bounds.top;
      return { ...element, frame: { x, y, width, height } };
    });
    return { frame, texts };
  }
  throw new Error("text_overflow");
}

export function composeHTML(spec: DocumentSpec, composition: Composition, panels: (Panel | undefined)[] = []): DocumentSpec {
  const { font, accent, title, sections } = composition;
  const input = inputFromSpec(spec, "");
  const background = spec.elements[0];
  check(background?.kind === "image" && spec.canvas.width === 1080 && spec.canvas.height === 1350 &&
    input.sections.length === sections.length);
  const copy = spec.elements.filter((el): el is TextElement => el.kind === "text");
  function field(name: string) {
    const layer = copy.find(el => el.id === "poster-" + name);
    check(layer);
    return layer;
  }

  const blocks = [title, ...sections].map((block, index) => {
    const panel = panels[index];
    if (!panel) return block;
    return { ...block, x: panel.x, y: panel.y, width: panel.width, opacity: 0,
      padding: Math.min(index ? 30 : 22, Math.floor(panel.height * 0.11)),
      headingSize: Math.max(block.headingSize, index ? 46 : 76),
      bodySize: Math.max(block.bodySize, 34), ink: readableInk(block.ink, panel) };
  });
  const elements: DocumentElement[] = [background];
  const host = document.createElement("div");
  host.style.cssText = "position:fixed;inset:0;visibility:hidden;pointer-events:none";
  host.lang = "vi";
  const shadow = host.attachShadow({ mode: "closed" });
  const context = typeof CanvasRenderingContext2D === "undefined" ? null : document.createElement("canvas").getContext("2d");
  document.body.append(host);
  try {
    blocks.forEach((block, index) => {
      // Any lower card overlapping this column forms a hard bottom edge.
      let bottom = spec.canvas.height;
      for (const other of blocks) {
        if (other === block || other.x >= block.x + block.width || block.x >= other.x + other.width) continue;
        if (other.y === block.y) throw new Error("text_overflow");
        if (other.y > block.y) bottom = Math.min(bottom, other.y);
      }
      const layers = index ? [field("heading-" + index), field("body-" + index)] : [field("title")];
      if (index && input.structure === "sequence") layers.unshift(field("step-" + index));
      const panel = panels[index];
      const available = Math.min(bottom - block.y, panel?.height ?? Infinity);
      const { frame, texts } = fitCard(shadow, block, available, layers, composition, context);
      if (panel) {
        const offset = Math.floor((available - frame.height) / 2);
        frame.y += offset;
        for (const text of texts) {
          text.frame.y += offset;
          text.style.color = readableInk(text.style.color, panel);
        }
      }
      const prefix = input.structure === "grid" ? "card" : input.structure === "editorial" ? "panel" : "paper";
      elements.push({
        kind: "shape", shapeType: "rectangle", id: "poster-" + prefix + "-" + index, frame,
        locks: { position: false, size: false, content: false },
        style: { fill: block.paper, stroke: block.paper, strokeWidth: 0, cornerRadius: block.radius },
      }, ...texts);
    });
    elements.push(...customLayers(spec));
    check(elements.filter(el => el.kind === "text").length === copy.length);
    return { ...spec, theme: { fontFamily: font, primaryColor: accent }, elements };
  } finally {
    host.remove();
  }
}
