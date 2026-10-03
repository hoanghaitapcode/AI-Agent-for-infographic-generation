import type { DocumentSpec, ImageElement, ShapeElement, TextElement } from "../../editor/types";
import { ExportError, type AssetLoader } from "./types";

export interface RenderCanvasOptions {
  loadAsset?: AssetLoader;
  assetBaseUrl?: string;
  targetCanvas?: HTMLCanvasElement;
}

export function drawRoundedRectPath(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  width: number,
  height: number,
  radius: number
): void {
  const r = Math.min(radius, width / 2, height / 2);
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.lineTo(x + width - r, y);
  ctx.quadraticCurveTo(x + width, y, x + width, y + r);
  ctx.lineTo(x + width, y + height - r);
  ctx.quadraticCurveTo(x + width, y + height, x + width - r, y + height);
  ctx.lineTo(x + r, y + height);
  ctx.quadraticCurveTo(x, y + height, x, y + height - r);
  ctx.lineTo(x, y + r);
  ctx.quadraticCurveTo(x, y, x + r, y);
  ctx.closePath();
}

export function drawImageWithFit(
  ctx: CanvasRenderingContext2D,
  img: CanvasImageSource,
  x: number,
  y: number,
  w: number,
  h: number,
  fit: "contain" | "cover" | "fill"
): void {
  const naturalWidth = (img as HTMLImageElement).naturalWidth || (img as HTMLImageElement).width || w;
  const naturalHeight = (img as HTMLImageElement).naturalHeight || (img as HTMLImageElement).height || h;

  if (fit === "fill" || naturalWidth <= 0 || naturalHeight <= 0) {
    ctx.drawImage(img, x, y, w, h);
    return;
  }

  const imgRatio = naturalWidth / naturalHeight;
  const frameRatio = w / h;

  if (fit === "contain") {
    let destW = w;
    let destH = h;
    let destX = x;
    let destY = y;

    if (imgRatio > frameRatio) {
      destH = w / imgRatio;
      destY = y + (h - destH) / 2;
    } else {
      destW = h * imgRatio;
      destX = x + (w - destW) / 2;
    }

    ctx.drawImage(img, destX, destY, destW, destH);
  } else if (fit === "cover") {
    let srcX = 0;
    let srcY = 0;
    let srcW = naturalWidth;
    let srcH = naturalHeight;

    if (imgRatio > frameRatio) {
      srcW = naturalHeight * frameRatio;
      srcX = (naturalWidth - srcW) / 2;
    } else {
      srcH = naturalWidth / frameRatio;
      srcY = (naturalHeight - srcH) / 2;
    }

    ctx.drawImage(img, srcX, srcY, srcW, srcH, x, y, w, h);
  }
}

export async function defaultLoadAsset(
  assetId: string,
  assetBaseUrl: string = "/api/v1/assets"
): Promise<HTMLImageElement> {
  const url = `${assetBaseUrl}/${encodeURIComponent(assetId)}`;
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.crossOrigin = "anonymous";
    img.onload = () => resolve(img);
    img.onerror = () => {
      reject(
        new ExportError(
          "asset_load_failed",
          `Không thể tải hình ảnh cho asset ID "${assetId}". Lỗi kết nối, CORS hoặc không tìm thấy tài nguyên.`
        )
      );
    };
    img.src = url;
  });
}

function renderTextElement(
  ctx: CanvasRenderingContext2D,
  element: TextElement,
  themeFontFamily?: string
): void {
  ctx.save();

  if (element.frame.opacity !== undefined) {
    ctx.globalAlpha = Math.max(0, Math.min(1, element.frame.opacity));
  }

  const cx = element.frame.x + element.frame.width / 2;
  const cy = element.frame.y + element.frame.height / 2;
  if (element.frame.rotation) {
    ctx.translate(cx, cy);
    ctx.rotate((element.frame.rotation * Math.PI) / 180);
    ctx.translate(-cx, -cy);
  }

  const fontSize = element.style.fontSize || 16;
  const fontWeight = element.style.fontWeight || "400";
  const fontFamily = themeFontFamily ? `"${themeFontFamily}", sans-serif` : "sans-serif";
  ctx.font = `${fontWeight} ${fontSize}px ${fontFamily}`;
  ctx.fillStyle = element.style.color || "#000000";
  ctx.textBaseline = "top";

  let startX = element.frame.x;
  if (element.style.textAlign === "center") {
    ctx.textAlign = "center";
    startX = element.frame.x + element.frame.width / 2;
  } else if (element.style.textAlign === "right") {
    ctx.textAlign = "right";
    startX = element.frame.x + element.frame.width;
  } else {
    ctx.textAlign = "left";
    startX = element.frame.x;
  }

  const lines = (element.text || "").split("\n");
  const lineHeight = fontSize * 1.25;
  for (let i = 0; i < lines.length; i++) {
    ctx.fillText(lines[i], startX, element.frame.y + i * lineHeight);
  }

  ctx.restore();
}

function renderShapeElement(
  ctx: CanvasRenderingContext2D,
  element: ShapeElement
): void {
  ctx.save();

  if (element.frame.opacity !== undefined) {
    ctx.globalAlpha = Math.max(0, Math.min(1, element.frame.opacity));
  }

  const cx = element.frame.x + element.frame.width / 2;
  const cy = element.frame.y + element.frame.height / 2;
  if (element.frame.rotation) {
    ctx.translate(cx, cy);
    ctx.rotate((element.frame.rotation * Math.PI) / 180);
    ctx.translate(-cx, -cy);
  }

  ctx.fillStyle = element.style.fill || "transparent";
  ctx.strokeStyle = element.style.stroke || "transparent";
  ctx.lineWidth = element.style.strokeWidth || 0;

  if (element.shapeType === "rectangle") {
    const radius = element.style.cornerRadius || 0;
    if (radius > 0) {
      if (typeof ctx.roundRect === "function") {
        ctx.beginPath();
        ctx.roundRect(
          element.frame.x,
          element.frame.y,
          element.frame.width,
          element.frame.height,
          radius
        );
      } else {
        drawRoundedRectPath(
          ctx,
          element.frame.x,
          element.frame.y,
          element.frame.width,
          element.frame.height,
          radius
        );
      }
    } else {
      ctx.beginPath();
      ctx.rect(
        element.frame.x,
        element.frame.y,
        element.frame.width,
        element.frame.height
      );
    }

    if (element.style.fill && element.style.fill !== "transparent") {
      ctx.fill();
    }
    if (
      element.style.strokeWidth &&
      element.style.stroke &&
      element.style.stroke !== "transparent"
    ) {
      ctx.stroke();
    }
  } else if (element.shapeType === "ellipse") {
    ctx.beginPath();
    ctx.ellipse(
      element.frame.x + element.frame.width / 2,
      element.frame.y + element.frame.height / 2,
      element.frame.width / 2,
      element.frame.height / 2,
      0,
      0,
      2 * Math.PI
    );
    if (element.style.fill && element.style.fill !== "transparent") {
      ctx.fill();
    }
    if (
      element.style.strokeWidth &&
      element.style.stroke &&
      element.style.stroke !== "transparent"
    ) {
      ctx.stroke();
    }
  } else if (element.shapeType === "line") {
    ctx.beginPath();
    ctx.moveTo(element.frame.x, element.frame.y);
    ctx.lineTo(
      element.frame.x + element.frame.width,
      element.frame.y + element.frame.height
    );
    if (element.style.strokeWidth && element.style.stroke) {
      ctx.stroke();
    }
  }

  ctx.restore();
}

async function renderImageElement(
  ctx: CanvasRenderingContext2D,
  element: ImageElement,
  loadAsset: AssetLoader
): Promise<void> {
  if (!element.assetId) {
    throw new ExportError(
      "asset_load_failed",
      `Phần tử ảnh "${element.id}" không có assetId. Không thể xuất tệp PNG khi tài liệu thiếu hình ảnh.`
    );
  }

  const img = await loadAsset(element.assetId);

  ctx.save();

  if (element.frame.opacity !== undefined) {
    ctx.globalAlpha = Math.max(0, Math.min(1, element.frame.opacity));
  }

  const cx = element.frame.x + element.frame.width / 2;
  const cy = element.frame.y + element.frame.height / 2;
  if (element.frame.rotation) {
    ctx.translate(cx, cy);
    ctx.rotate((element.frame.rotation * Math.PI) / 180);
    ctx.translate(-cx, -cy);
  }

  // Clip to frame boundary
  ctx.beginPath();
  ctx.rect(
    element.frame.x,
    element.frame.y,
    element.frame.width,
    element.frame.height
  );
  ctx.clip();

  drawImageWithFit(
    ctx,
    img,
    element.frame.x,
    element.frame.y,
    element.frame.width,
    element.frame.height,
    element.fit || "contain"
  );

  ctx.restore();
}

export async function renderSpecToCanvas(
  spec: DocumentSpec,
  options: RenderCanvasOptions = {}
): Promise<HTMLCanvasElement> {
  const width = spec.canvas.width || 1080;
  const height = spec.canvas.height || 1440;

  const canvas = options.targetCanvas || document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;

  const ctx = canvas.getContext("2d");
  if (!ctx) {
    throw new ExportError(
      "canvas_error",
      "Không thể khởi tạo ngữ cảnh vẽ 2D (Canvas 2D context)."
    );
  }

  // Chờ phông chữ tải hoàn tất nếu môi trường hỗ trợ
  if (typeof document !== "undefined" && document.fonts && document.fonts.ready) {
    try {
      await document.fonts.ready;
    } catch {
      // Tiếp tục nếu font ready lỗi nhẹ, không gián đoạn nếu font hệ thống sẵn sàng
    }
  }

  // 1. Vẽ nền (Background)
  ctx.fillStyle = spec.canvas.backgroundColor || "#ffffff";
  ctx.fillRect(0, 0, width, height);

  // 2. Tải asset loader
  const loader =
    options.loadAsset ||
    ((id: string) => defaultLoadAsset(id, options.assetBaseUrl));

  // 3. Render các phần tử theo thứ tự layer (từ dưới lên trên)
  // Tuyệt đối KHÔNG vẽ selection decoration, viền chọn, chốt resize hay icon lock
  for (const element of spec.elements) {
    switch (element.kind) {
      case "text":
        renderTextElement(ctx, element as TextElement, spec.theme?.fontFamily);
        break;
      case "shape":
        renderShapeElement(ctx, element as ShapeElement);
        break;
      case "image":
        await renderImageElement(ctx, element as ImageElement, loader);
        break;
    }
  }

  return canvas;
}
