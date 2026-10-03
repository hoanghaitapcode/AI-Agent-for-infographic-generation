"use client";

import { useCallback, useState } from "react";
import type { DocumentSpec } from "../../editor/types";
import { downloadBlob, exportDocumentAsPng } from "./exportPng";
import type { AssetLoader, ExportPngResult } from "./types";

export interface UseExportPngOptions {
  projectId: string;
  loadAsset?: AssetLoader;
  assetBaseUrl?: string;
  autoDownload?: boolean;
}

export function useExportPng({
  projectId,
  loadAsset,
  assetBaseUrl,
  autoDownload = true,
}: UseExportPngOptions) {
  const [isExporting, setIsExporting] = useState(false);
  const [exportError, setExportError] = useState<string | null>(null);

  const clearExportError = useCallback(() => {
    setExportError(null);
  }, []);

  const exportPng = useCallback(
    async (
      spec: DocumentSpec,
      isDirty: boolean = false
    ): Promise<ExportPngResult> => {
      setIsExporting(true);
      setExportError(null);

      try {
        const result = await exportDocumentAsPng({
          projectId,
          spec,
          isDirty,
          loadAsset,
          assetBaseUrl,
        });

        if (autoDownload) {
          downloadBlob(result.blob, result.filename);
        }

        return result;
      } catch (err: unknown) {
        const msg =
          err instanceof Error
            ? err.message
            : "Đã xảy ra lỗi không xác định khi xuất tệp PNG.";
        setExportError(msg);
        throw err;
      } finally {
        setIsExporting(false);
      }
    },
    [assetBaseUrl, autoDownload, loadAsset, projectId]
  );

  return {
    exportPng,
    isExporting,
    exportError,
    clearExportError,
  };
}
