import { renderSpecToCanvas } from "@/features/data-versions/export/canvasRenderer";
import type { AssetLoader } from "@/features/data-versions/export/types";
import { textStyle, wrapText } from "@/features/editor/canvas/textLayout";
import type { DocumentSpec } from "@/features/editor/types";

/** Validate against the same fonts and wrapping used for the exported bitmap. */
export async function renderPosterCanvas(spec: DocumentSpec, loadAsset: AssetLoader): Promise<HTMLCanvasElement> {
  const canvas = await renderSpecToCanvas(spec, { loadAsset });
  const context = canvas.getContext("2d");
  if (!context) throw new Error("canvas_error");
  for (const element of spec.elements) {
    if (element.kind !== "text") continue;
    const { font, lineHeight } = textStyle(element, spec.theme.fontFamily);
    context.font = font;
    const { width, height } = element.frame;
    const measure = (line: string) => context.measureText(line).width;
    const lines = wrapText(element.text, width, measure);
    if (lines.length * lineHeight > height || lines.some(line => measure(line) > width)) {
      throw new Error("text_overflow");
    }
  }
  return canvas;
}
