import { beforeEach, describe, expect, it, vi } from "vitest";
import type { DocumentSpec, TextElement } from "@/features/editor/types";
import { renderPosterCanvas } from "./canvasRenderer";

const locks = { position: false, size: false, content: false };
const title: TextElement = {
  id: "poster-title", kind: "text", role: "heading", text: "Cốm làng\nVòng", locks,
  frame: { x: 40, y: 20, width: 200, height: 100 },
  style: { fontSize: 40, fontWeight: "700", color: "#112233", textAlign: "left" },
};
const spec: DocumentSpec = {
  schemaVersion: 1, documentId: "test", revision: 1,
  canvas: { width: 1080, height: 1350, backgroundColor: "#FFFFFF" },
  theme: { fontFamily: "Arial", primaryColor: "#112233" },
  elements: [{
    id: "poster-background", kind: "image", assetId: "private-image", altText: "", locks,
    frame: { x: 0, y: 0, width: 1080, height: 1350 }, fit: "cover",
  }, title],
};

describe("Canvas poster rendering", () => {
  const asset = { naturalWidth: 768, naturalHeight: 1024 } as HTMLImageElement;
  const loadAsset = vi.fn(async () => asset);
  const drawImage = vi.fn();
  const fillText = vi.fn();
  beforeEach(() => {
    vi.clearAllMocks();
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
      drawImage, fillText, measureText: (line: string) => ({ width: line.length * 20 }),
      fillRect: vi.fn(), save: vi.fn(), restore: vi.fn(), beginPath: vi.fn(), rect: vi.fn(), clip: vi.fn(),
    } as unknown as CanvasRenderingContext2D);
  });

  it("renders the protected background with the centered crop and preserves Vietnamese lines", async () => {
    const canvas = await renderPosterCanvas(spec, loadAsset);
    expect([canvas.width, canvas.height]).toEqual([1080, 1350]);
    expect(loadAsset).toHaveBeenCalledWith("private-image");
    expect(drawImage).toHaveBeenCalledWith(asset, 0, 32, 768, 960, 0, 0, 1080, 1350);
    expect(fillText.mock.calls).toEqual([["Cốm làng", 40, 60], ["Vòng", 40, 110]]);
  });

  it.each([{ width: 10, height: 1000 }, { width: 200, height: 99 }])("rejects clipped text in %o", async frame => {
    const edited = { ...title, frame: { ...title.frame, ...frame } };
    await expect(renderPosterCanvas({ ...spec, elements: [edited] }, loadAsset)).rejects.toThrow("text_overflow");
  });

  it("propagates missing asset errors instead of returning a blank page", async () => {
    loadAsset.mockRejectedValueOnce(new Error("asset_load_failed"));
    await expect(renderPosterCanvas(spec, loadAsset)).rejects.toThrow("asset_load_failed");
  });
});
