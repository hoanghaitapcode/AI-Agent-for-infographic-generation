import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DocumentSpec } from "@/features/editor/types";
import { renderPosterHTML } from "./htmlRenderer";

const locks = { position: false, size: false, content: false };
const frame = { x: 42, y: 60, width: 960, height: 160 };
const copy = 'Hà Nội & phố cổ\n<img src="x" onerror="alert(1)">';
const spec: DocumentSpec = {
  documentId: "poster", revision: 1, schemaVersion: 1,
  canvas: { width: 1080, height: 1350, backgroundColor: "#FFFFFF" },
  theme: { fontFamily: "Trebuchet MS", primaryColor: "#112233" },
  elements: [
    {
      kind: "image", id: "bg", assetId: "private-image", altText: "", fit: "cover", locks,
      frame: { x: 0, y: 0, width: 1080, height: 1350 },
    },
    {
      kind: "shape", id: "paper", shapeType: "rectangle", frame: { ...frame, opacity: 0.8 }, locks,
      style: { fill: "#FFFFFF", stroke: "#000000", strokeWidth: 0, cornerRadius: 8 },
    },
    {
      kind: "text", id: "title", role: "heading", text: copy, frame, locks,
      style: { fontSize: 52, fontWeight: "700", color: "#112233", textAlign: "center" },
    },
  ],
};

describe("HTML poster rendering", () => {
  const drawImage = vi.fn();
  const decode = vi.fn();
  const asset = { naturalWidth: 768, naturalHeight: 1024 } as HTMLImageElement;
  const loadAsset = vi.fn(async () => asset);

  beforeEach(() => {
    vi.clearAllMocks();
    vi.stubGlobal("Image", class { src = ""; decode = decode; });
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({
      drawImage, fillRect: vi.fn(), save: vi.fn(), restore: vi.fn(),
      beginPath: vi.fn(), rect: vi.fn(), clip: vi.fn(),
    } as unknown as CanvasRenderingContext2D);
  });
  afterEach(() => { vi.unstubAllGlobals(); });

  it("draws the cropped asset then a standalone HTML overlay with literal Vietnamese text", async () => {
    const canvas = await renderPosterHTML(spec, loadAsset);
    expect([canvas.width, canvas.height]).toEqual([1080, 1350]);
    expect(loadAsset).toHaveBeenCalledWith("private-image");
    expect(drawImage).toHaveBeenNthCalledWith(1, asset, 0, 32, 768, 960, 0, 0, 1080, 1350);
    expect(decode).toHaveBeenCalledOnce();
    const [overlay, x, y] = drawImage.mock.calls[1];
    expect([x, y]).toEqual([0, 0]);
    const xml = decodeURIComponent(overlay.src.split(",")[1]);
    expect(xml).not.toContain("private-image");
    const svg = new DOMParser().parseFromString(xml, "image/svg+xml");
    expect(svg.querySelector("img")).toBeNull();
    const page = svg.querySelector("foreignObject")!.firstElementChild!;
    const [paper, title] = Array.from(page.children) as HTMLElement[];
    expect(paper.style.borderRadius).toBe("8px");
    expect(paper.style.opacity).toBe("0.8");
    expect(title.textContent).toBe(copy);
    expect(title.style.left).toBe("42px");
    expect(title.style.fontFamily).toContain("Trebuchet MS");
    expect(title.style.textAlign).toBe("center");
    expect(title.style.whiteSpace).toBe("pre-wrap");
  });

  it("rejects excessive text before loading assets and removes the measuring DOM", async () => {
    const count = document.body.childElementCount;
    vi.spyOn(Element.prototype, "scrollHeight", "get").mockImplementation(function (this: Element) {
      return this.textContent === copy ? 100 : 0;
    });
    await expect(renderPosterHTML(spec, loadAsset)).rejects.toThrow("text_overflow");
    expect(document.body.childElementCount).toBe(count);
    expect(loadAsset).not.toHaveBeenCalled();
  });

  it("tolerates one pixel of rounding but never exports a failed snapshot", async () => {
    vi.spyOn(Element.prototype, "scrollWidth", "get").mockReturnValue(1);
    decode.mockRejectedValueOnce(new Error("decode failed"));
    await expect(renderPosterHTML(spec, loadAsset)).rejects.toThrow("decode failed");
    expect(drawImage).toHaveBeenCalledTimes(1);
  });
});
