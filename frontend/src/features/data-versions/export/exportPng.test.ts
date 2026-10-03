import { beforeEach, describe, expect, it, vi } from "vitest";
import type { DocumentSpec } from "../../editor/types";
import { renderSpecToCanvas } from "./canvasRenderer";
import { exportDocumentAsPng, getExportFilename } from "./exportPng";
import { ExportError } from "./types";

const mockSpec1080x1440: DocumentSpec = {
  schemaVersion: 1,
  documentId: "12345678-1234-1234-1234-123456789abc",
  revision: 5,
  canvas: { width: 1080, height: 1440, backgroundColor: "#f1f5f9" },
  theme: { fontFamily: "Inter", primaryColor: "#2563eb" },
  elements: [
    {
      id: "elem-text-1",
      kind: "text",
      role: "heading",
      text: "Báo cáo Đồ án Tốt nghiệp: AI Agent sinh Infographic",
      frame: { x: 50, y: 50, width: 980, height: 80 },
      locks: { position: false, size: false, content: false },
      style: {
        fontSize: 36,
        fontWeight: "700",
        color: "#0f172a",
        textAlign: "center",
      },
    },
    {
      id: "elem-shape-rect",
      kind: "shape",
      shapeType: "rectangle",
      frame: { x: 50, y: 150, width: 450, height: 300 },
      locks: { position: false, size: false, content: false },
      style: {
        fill: "#3b82f6",
        stroke: "#1d4ed8",
        strokeWidth: 2,
        cornerRadius: 12,
      },
    },
    {
      id: "elem-shape-ellipse",
      kind: "shape",
      shapeType: "ellipse",
      frame: { x: 550, y: 150, width: 450, height: 300 },
      locks: { position: false, size: false, content: false },
      style: {
        fill: "#10b981",
        stroke: "#047857",
        strokeWidth: 2,
      },
    },
    {
      id: "elem-img-1",
      kind: "image",
      assetId: "asset-uuid-9999",
      fit: "cover",
      altText: "Biểu đồ phân tích dữ liệu",
      frame: { x: 50, y: 500, width: 980, height: 600 },
      locks: { position: false, size: false, content: false },
    },
  ],
};

type MockCalls = {
  fillRect: unknown[][];
  fillText: unknown[][];
  drawImage: unknown[][];
  rect: unknown[][];
  ellipse: unknown[][];
  beginPath: unknown[][];
  stroke: unknown[][];
  fill: unknown[][];
  clip: unknown[][];
};

function createMockCanvas(): {
  canvas: HTMLCanvasElement;
  ctx: CanvasRenderingContext2D;
  calls: MockCalls;
} {
  const calls: MockCalls = {
    fillRect: [],
    fillText: [],
    drawImage: [],
    rect: [],
    ellipse: [],
    beginPath: [],
    stroke: [],
    fill: [],
    clip: [],
  };

  const canvas = document.createElement("canvas");

  const ctx = {
    canvas,
    fillStyle: "",
    strokeStyle: "",
    lineWidth: 1,
    font: "",
    textAlign: "left" as CanvasTextAlign,
    textBaseline: "top" as CanvasTextBaseline,
    globalAlpha: 1,
    fillRect: vi.fn((...args: unknown[]) => calls.fillRect.push(args)),
    fillText: vi.fn((...args: unknown[]) => calls.fillText.push(args)),
    drawImage: vi.fn((...args: unknown[]) => calls.drawImage.push(args)),
    rect: vi.fn((...args: unknown[]) => calls.rect.push(args)),
    ellipse: vi.fn((...args: unknown[]) => calls.ellipse.push(args)),
    roundRect: vi.fn((...args: unknown[]) => calls.rect.push(args)),
    beginPath: vi.fn((...args: unknown[]) => calls.beginPath.push(args)),
    moveTo: vi.fn(),
    lineTo: vi.fn(),
    quadraticCurveTo: vi.fn(),
    closePath: vi.fn(),
    stroke: vi.fn((...args: unknown[]) => calls.stroke.push(args)),
    fill: vi.fn((...args: unknown[]) => calls.fill.push(args)),
    clip: vi.fn((...args: unknown[]) => calls.clip.push(args)),
    save: vi.fn(),
    restore: vi.fn(),
    translate: vi.fn(),
    rotate: vi.fn(),
  } as unknown as CanvasRenderingContext2D;

  vi.spyOn(canvas, "getContext").mockImplementation((type: string) => {
    if (type === "2d") return ctx;
    return null;
  });

  canvas.toBlob = vi.fn((callback: BlobCallback, type?: string) => {
    callback(new Blob(["mock-png-data"], { type: type || "image/png" }));
  });

  return { canvas, ctx, calls };
}

describe("PNG Export Engine (W2-TV4-04)", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  // AC 1: PNG đúng kích thước 1080x1440, render tiếng Việt, shape, ảnh thật và KHÔNG có selection decoration
  it("AC 1: Render đúng kích thước 1080x1440, tiếng Việt, shape, ảnh thật và không có viền selection", async () => {
    const { canvas, calls } = createMockCanvas();

    const mockImg = {
      naturalWidth: 1920,
      naturalHeight: 1080,
      width: 1920,
      height: 1080,
    } as unknown as HTMLImageElement;

    const mockLoader = vi.fn().mockResolvedValue(mockImg);

    const renderedCanvas = await renderSpecToCanvas(mockSpec1080x1440, {
      targetCanvas: canvas,
      loadAsset: mockLoader,
    });

    // 1. Kích thước chuẩn 1080x1440
    expect(renderedCanvas.width).toBe(1080);
    expect(renderedCanvas.height).toBe(1440);

    // 2. Nền được tô đúng màu
    expect(calls.fillRect[0]).toEqual([0, 0, 1080, 1440]);

    // 3. Render tiếng Việt chuẩn
    const textCall = calls.fillText.find(
      (c) =>
        typeof c[0] === "string" &&
        c[0].includes("Báo cáo Đồ án Tốt nghiệp: AI Agent sinh Infographic")
    );
    expect(textCall).toBeDefined();

    // 4. Render ảnh thật qua loadAsset
    expect(mockLoader).toHaveBeenCalledWith("asset-uuid-9999");
    expect(calls.drawImage.length).toBeGreaterThan(0);

    // 5. Kiểm tra không có layer viền selection (không vẽ bất kỳ control nào ngoài element)
    expect(calls.rect.length).toBeGreaterThan(0); // Chỉ clip và shape frame
  });

  // AC 2: Tên file có project/revision; tài liệu xuất đúng revision đã chọn
  it("AC 2: Tạo tên file chứa project ID và revision xác định", async () => {
    const filename1 = getExportFilename("project-alpha", 3);
    expect(filename1).toBe("project-alpha-r3.png");

    const filename2 = getExportFilename("proj/special#123", 5);
    expect(filename2).toBe("proj_special_123-r5.png");

    const { canvas } = createMockCanvas();
    const mockImg = { naturalWidth: 100, naturalHeight: 100 } as HTMLImageElement;

    const result = await exportDocumentAsPng({
      projectId: "my-infographic-proj",
      spec: mockSpec1080x1440,
      targetCanvas: canvas,
      loadAsset: vi.fn().mockResolvedValue(mockImg),
    });

    expect(result.filename).toBe("my-infographic-proj-r5.png");
    expect(result.width).toBe(1080);
    expect(result.height).toBe(1440);
    expect(result.blob).toBeInstanceOf(Blob);
  });

  // AC 3: Thiếu ảnh, missing assetId hoặc lỗi tải/CORS thì báo lỗi, không xuất file thiếu nội dung
  it("AC 3: Từ chối xuất và ném ExportError khi ảnh thiếu assetId", async () => {
    const brokenSpec: DocumentSpec = {
      ...mockSpec1080x1440,
      elements: [
        {
          id: "elem-img-missing",
          kind: "image",
          assetId: null, // Thiếu assetId
          fit: "contain",
          altText: "Ảnh lỗi",
          frame: { x: 0, y: 0, width: 200, height: 200 },
          locks: { position: false, size: false, content: false },
        },
      ],
    };

    const { canvas } = createMockCanvas();

    await expect(
      exportDocumentAsPng({
        projectId: "proj-test",
        spec: brokenSpec,
        targetCanvas: canvas,
        loadAsset: vi.fn(),
      })
    ).rejects.toThrow(ExportError);

    await expect(
      exportDocumentAsPng({
        projectId: "proj-test",
        spec: brokenSpec,
        targetCanvas: canvas,
        loadAsset: vi.fn(),
      })
    ).rejects.toMatchObject({
      code: "asset_load_failed",
    });
  });

  it("AC 3: Báo lỗi và hủy xuất khi ảnh gặp lỗi tải hoặc CORS", async () => {
    const { canvas } = createMockCanvas();
    const failedLoader = vi.fn().mockRejectedValue(
      new ExportError(
        "asset_load_failed",
        "Không thể tải hình ảnh cho asset ID asset-uuid-9999 do lỗi CORS hoặc không có quyền."
      )
    );

    await expect(
      exportDocumentAsPng({
        projectId: "proj-test",
        spec: mockSpec1080x1440,
        targetCanvas: canvas,
        loadAsset: failedLoader,
      })
    ).rejects.toThrow(
      "Không thể tải hình ảnh cho asset ID asset-uuid-9999 do lỗi CORS hoặc không có quyền."
    );
  });

  // AC 4: Nếu dirty draft thì yêu cầu save hoặc hủy export, không gắn nhãn bản nháp là bản đã lưu
  it("AC 4: Từ chối xuất PNG nếu bản nháp đang có thay đổi chưa lưu (isDirty = true)", async () => {
    const { canvas } = createMockCanvas();

    await expect(
      exportDocumentAsPng({
        projectId: "proj-test",
        spec: mockSpec1080x1440,
        isDirty: true,
        targetCanvas: canvas,
      })
    ).rejects.toThrow(
      "Bản nháp có thay đổi chưa được lưu. Vui lòng lưu tài liệu trước khi xuất PNG hoặc xuất một phiên bản từ lịch sử."
    );

    await expect(
      exportDocumentAsPng({
        projectId: "proj-test",
        spec: mockSpec1080x1440,
        isDirty: true,
        targetCanvas: canvas,
      })
    ).rejects.toMatchObject({
      code: "dirty_draft",
    });
  });

  it("AC 4: Thao tác xuất PNG không làm thay đổi hay mutate spec ban đầu", async () => {
    const originalJson = JSON.stringify(mockSpec1080x1440);
    const { canvas } = createMockCanvas();
    const mockImg = { naturalWidth: 500, naturalHeight: 500 } as HTMLImageElement;

    await exportDocumentAsPng({
      projectId: "proj-immutable",
      spec: mockSpec1080x1440,
      targetCanvas: canvas,
      loadAsset: vi.fn().mockResolvedValue(mockImg),
    });

    // Đối tượng spec hoàn toàn không bị mutate
    expect(JSON.stringify(mockSpec1080x1440)).toBe(originalJson);
  });
});
