"use client";

import { useCallback, useEffect, useRef, useState } from "react";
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
  const lifetime = useRef(0);
  const [exportScope, setExportScope] = useState({ projectId, loadAsset, assetBaseUrl });
  if (exportScope.projectId !== projectId || exportScope.loadAsset !== loadAsset || exportScope.assetBaseUrl !== assetBaseUrl) {
    setExportScope({ projectId, loadAsset, assetBaseUrl });
    setIsExporting(false);
    setExportError(null);
  }
  useEffect(() => {
    const currentLifetime = lifetime;
    return () => { ++currentLifetime.current; };
  }, [projectId, loadAsset, assetBaseUrl]);

  const clearExportError = useCallback(() => {
    setExportError(null);
  }, []);

  const exportPng = useCallback(
    async (
      spec: DocumentSpec,
      isDirty: boolean = false
    ): Promise<ExportPngResult> => {
      const scope = lifetime.current;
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

        if (autoDownload && scope === lifetime.current) {
          downloadBlob(result.blob, result.filename);
        }

        return result;
      } catch (err: unknown) {
        const msg =
          err instanceof Error
            ? err.message
            : "An unknown error occurred while exporting the PNG file.";
        if (scope === lifetime.current) setExportError(msg);
        throw err;
      } finally {
        if (scope === lifetime.current) setIsExporting(false);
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
