import { renderSpecToCanvas } from "@/features/data-versions/export/canvasRenderer";
import type { AssetLoader } from "@/features/data-versions/export/types";
import { textStyle } from "@/features/editor/canvas/textLayout";
import type { DocumentSpec, ShapeElement, TextElement } from "@/features/editor/types";

function htmlLayer(element: TextElement | ShapeElement, family: string) {
  const node = document.createElement("div");
  const { x, y, width, height, rotation, opacity } = element.frame;
  Object.assign(node.style, {
    position: "absolute", left: `${x}px`, top: `${y}px`,
    width: `${width}px`, height: `${height}px`, overflow: "hidden",
    opacity: String(opacity ?? 1), transform: rotation ? `rotate(${rotation}deg)` : "none",
  });
  if (element.kind === "shape") {
    if (element.shapeType !== "rectangle") throw new Error("unsupported_poster_layer");
    const { fill, stroke, strokeWidth, cornerRadius } = element.style;
    node.style.backgroundColor = fill;
    node.style.borderRadius = `${cornerRadius ?? 0}px`;
    if (strokeWidth) {
      node.style.outline = `${strokeWidth}px solid ${stroke}`;
      node.style.outlineOffset = `-${strokeWidth / 2}px`;
    }
    return node;
  }

  const style = textStyle(element, family);
  const heading = element.role === "heading";
  // Treat the entire copy as plain text, including any markup-like input.
  node.textContent = element.text;
  Object.assign(node.style, {
    fontFamily: style.fontFamily, fontWeight: style.fontWeight, fontSize: `${style.fontSize}px`,
    lineHeight: `${style.lineHeight}px`, color: style.color, textAlign: style.textAlign,
    whiteSpace: "pre-wrap", overflowWrap: "anywhere", letterSpacing: heading ? "-0.025em" : "normal",
  });
  node.style.setProperty("text-wrap-style", heading ? "balance" : "pretty");
  return node;
}

function measureOverlay(page: HTMLElement) {
  // Isolate measurements from Studio styles, as in the standalone SVG image.
  const host = document.createElement("div");
  host.style.cssText = "position:fixed;inset:0;visibility:hidden;pointer-events:none";
  host.attachShadow({ mode: "closed" }).append(page);
  document.body.append(host);
  try {
    for (const child of page.children) {
      // scroll/client sizes are rounded to integer pixels independently.
      if (child.scrollHeight > child.clientHeight + 1 || child.scrollWidth > child.clientWidth + 1) {
        throw new Error("text_overflow");
      }
    }
  } finally {
    host.remove();
  }
}

async function rasterize(page: HTMLElement, { width, height }: DocumentSpec["canvas"]) {
  const namespace = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(namespace, "svg");
  const content = document.createElementNS(namespace, "foreignObject");
  for (const node of [svg, content]) {
    node.setAttribute("width", String(width));
    node.setAttribute("height", String(height));
  }
  content.append(page);
  svg.append(content);
  const image = new Image();
  image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(svg))}`;
  await image.decode();
  return image;
}

/** Render the poster's HTML typography once for both the preview and the PNG. */
export async function renderPosterHTML(spec: DocumentSpec, loadAsset: AssetLoader): Promise<HTMLCanvasElement> {
  const [background, ...layers] = spec.elements;
  if (background?.kind !== "image") throw new Error("missing_poster_background");
  const page = document.createElement("div");
  page.lang = "vi";
  page.style.cssText = "position:relative;width:100%;height:100%;overflow:hidden";
  for (const layer of layers) {
    if (layer.kind === "image") throw new Error("unsupported_poster_layer");
    page.append(htmlLayer(layer, spec.theme.fontFamily));
  }
  measureOverlay(page);

  // Keep the authenticated background outside the SVG and share Canvas cropping.
  const [canvas, overlay] = await Promise.all([
    renderSpecToCanvas({ ...spec, elements: [background] }, { loadAsset }),
    rasterize(page, spec.canvas),
  ]);
  const context = canvas.getContext("2d");
  if (!context) throw new Error("canvas_error");
  context.drawImage(overlay, 0, 0);
  return canvas;
}
