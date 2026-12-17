import { drawImageWithFit } from "@/features/data-versions/export/canvasRenderer";
import type { AssetLoader } from "@/features/data-versions/export/types";
import type { DocumentSpec } from "@/features/editor/types";
import { requestJson } from "@/lib/api/client";
import { composeHTML, readComposition } from "./composition";
import { renderPosterHTML } from "./htmlRenderer";
import type { PosterInput } from "./layout";
import { backgroundOf } from "./model";
import { findPanels } from "./panels";
import { avoidArtwork } from "./placement";

// Send only the visible, flattened background crop. Never forward an asset
// URL, editor screenshot, document metadata or the original source article.
export async function requestComposition(project: string, spec: DocumentSpec, input: PosterInput,
  loadAsset: AssetLoader, signal: AbortSignal) {
  const id = backgroundOf(spec);
  if (!id) throw new Error("missing_poster_background");
  const image = await loadAsset(id);
  signal.throwIfAborted();
  const canvas = document.createElement("canvas");
  canvas.width = 512;
  canvas.height = 640;
  const context = canvas.getContext("2d");
  if (!context) throw new Error("canvas_error");
  context.fillStyle = spec.canvas.backgroundColor;
  context.fillRect(0, 0, canvas.width, canvas.height);
  drawImageWithFit(context, image, 0, 0, canvas.width, canvas.height, "cover");
  const preview = canvas.toDataURL("image/jpeg", 0.82).split(",")[1];
  const composition = await requestJson(`/api/v1/projects/${encodeURIComponent(project)}/images/compose-poster`,
    { method: "POST", body: { ...input, preview }, signal, timeoutMs: 58000 }, readComposition);
  signal.throwIfAborted();
  const pixels = context.getImageData(0, 0, canvas.width, canvas.height);
  const panels = findPanels(input, pixels);
  let composed: DocumentSpec;
  try {
    composed = composeHTML(spec, composition, panels);
  } catch (error) {
    if (!panels.length) throw error;
    composed = composeHTML(spec, composition);
  }
  const next = avoidArtwork(composed, input, pixels);
  // Check the final browser wrapping and SVG decoding before replacing the draft.
  await renderPosterHTML(next, loadAsset);
  return next;
}
