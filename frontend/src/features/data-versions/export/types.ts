import type { DocumentSpec } from "../../../features/editor/types";

export type ExportErrorCode =
  | "dirty_draft"
  | "asset_load_failed"
  | "font_load_failed"
  | "canvas_error";

export class ExportError extends Error {
  readonly code: ExportErrorCode;

  constructor(code: ExportErrorCode, message: string) {
    super(message);
    this.name = "ExportError";
    this.code = code;
  }
}

export type AssetLoader = (assetId: string) => Promise<HTMLImageElement>;

export interface ExportPngOptions {
  projectId: string;
  spec: DocumentSpec;
  isDirty?: boolean;
  assetBaseUrl?: string;
  loadAsset?: AssetLoader;
  targetCanvas?: HTMLCanvasElement;
}

export interface ExportPngResult {
  filename: string;
  blob: Blob;
  width: number;
  height: number;
}
