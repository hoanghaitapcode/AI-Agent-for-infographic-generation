"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { DocumentSpec } from "../../editor/types";
import { versionAPI, VersionAPIError } from "../api";
import { versionCache } from "../cache";
import type { VersionAPI, VersionSummary } from "../types";

export interface UseVersionHistoryOptions {
  projectId: string;
  userId?: string;
  api?: VersionAPI;
  pageSize?: number;
  autoLoad?: boolean;
}

export function useVersionHistory({
  projectId,
  userId = "default-user",
  api = versionAPI,
  pageSize = 20,
  autoLoad = true,
}: UseVersionHistoryOptions) {
  const [versions, setVersions] = useState<VersionSummary[]>(() => {
    return versionCache.get(userId, projectId)?.versions ?? [];
  });
  const [loading, setLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [hasMore, setHasMore] = useState<boolean>(() => {
    return versionCache.get(userId, projectId)?.hasMore ?? false;
  });
  const [error, setError] = useState<string | null>(null);
  const [errorCode, setErrorCode] = useState<string | null>(null);

  // Snapshot preview state - hoàn toàn tách biệt với editor draft
  const [selectedRevision, setSelectedRevision] = useState<number | null>(null);
  const [previewSpec, setPreviewSpec] = useState<DocumentSpec | null>(null);
  const [loadingPreview, setLoadingPreview] = useState(false);
  const [previewError, setPreviewError] = useState<string | null>(null);

  // Restore state
  const [isRestoring, setIsRestoring] = useState(false);
  const [restoreError, setRestoreError] = useState<string | null>(null);
  const [restoreErrorCode, setRestoreErrorCode] = useState<string | null>(null);

  const abortControllerRef = useRef<AbortController | null>(null);

  // Hàm load trang đầu tiên (offset 0)
  const loadInitial = useCallback(
    async (bypassCache = false) => {
      if (!projectId) return;

      // Kiểm tra cache trước nếu không yêu cầu làm mới
      if (!bypassCache) {
        const cached = versionCache.get(userId, projectId);
        if (cached && cached.versions.length > 0) {
          setVersions(cached.versions);
          setHasMore(cached.hasMore);
          setError(null);
          setErrorCode(null);
          return;
        }
      }

      abortControllerRef.current?.abort();
      const controller = new AbortController();
      abortControllerRef.current = controller;

      setLoading(true);
      setError(null);
      setErrorCode(null);

      try {
        const response = await api.list(
          projectId,
          { limit: pageSize, offset: 0 },
          controller.signal
        );

        setVersions(response.items);
        const canLoadMore = response.items.length === pageSize;
        setHasMore(canLoadMore);

        // Lưu vào cache theo phiên/tài khoản
        versionCache.set(userId, projectId, {
          versions: response.items,
          hasMore: canLoadMore,
          offset: response.items.length,
          snapshots:
            versionCache.get(userId, projectId)?.snapshots ?? new Map(),
        });
      } catch (err: unknown) {
        if (err instanceof DOMException && err.name === "AbortError") return;
        const msg =
          err instanceof Error
            ? err.message
            : "Không thể tải danh sách phiên bản.";
        const code = err instanceof VersionAPIError ? err.code : "error";
        setError(msg);
        setErrorCode(code);
      } finally {
        setLoading(false);
      }
    },
    [api, pageSize, projectId, userId]
  );

  // Hàm tải thêm trang tiếp theo (Load More pagination)
  const loadMore = useCallback(async () => {
    if (loading || loadingMore || !hasMore || !projectId) return;

    setLoadingMore(true);
    setError(null);

    try {
      const offset = versions.length;
      const response = await api.list(
        projectId,
        { limit: pageSize, offset },
        undefined
      );

      const nextItems = [...versions, ...response.items];
      setVersions(nextItems);
      const canLoadMore = response.items.length === pageSize;
      setHasMore(canLoadMore);

      // Cập nhật cache
      const cached = versionCache.get(userId, projectId);
      versionCache.set(userId, projectId, {
        versions: nextItems,
        hasMore: canLoadMore,
        offset: nextItems.length,
        snapshots: cached?.snapshots ?? new Map(),
      });
    } catch (err: unknown) {
      const msg =
        err instanceof Error
          ? err.message
          : "Không thể tải thêm các phiên bản cũ.";
      const code = err instanceof VersionAPIError ? err.code : "error";
      setError(msg);
      setErrorCode(code);
    } finally {
      setLoadingMore(false);
    }
  }, [api, hasMore, loading, loadingMore, pageSize, projectId, userId, versions]);

  // Làm mới lịch sử (ví dụ sau khi Save) - CHỈ cập nhật danh sách version, không can thiệp draft
  const refresh = useCallback(async () => {
    await loadInitial(true);
  }, [loadInitial]);

  // Xem trước một revision (Preview Snapshot)
  const selectRevision = useCallback(
    async (revision: number) => {
      setSelectedRevision(revision);
      setPreviewError(null);

      // Kiểm tra cache snapshot
      const cachedSnapshot = versionCache.getSnapshot(
        userId,
        projectId,
        revision
      );
      if (cachedSnapshot) {
        setPreviewSpec(cachedSnapshot);
        return;
      }

      setLoadingPreview(true);
      try {
        const spec = await api.get(projectId, revision);
        setPreviewSpec(spec);
        versionCache.setSnapshot(userId, projectId, revision, spec);
      } catch (err: unknown) {
        const msg =
          err instanceof Error
            ? err.message
            : `Không thể tải nội dung phiên bản r${revision}.`;
        setPreviewError(msg);
        setPreviewSpec(null);
      } finally {
        setLoadingPreview(false);
      }
    },
    [api, projectId, userId]
  );

  const clearRestoreError = useCallback(() => {
    setRestoreError(null);
    setRestoreErrorCode(null);
  }, []);

  // Đóng xem trước để quay lại draft hiện tại
  const closePreview = useCallback(() => {
    setSelectedRevision(null);
    setPreviewSpec(null);
    setPreviewError(null);
    clearRestoreError();
  }, [clearRestoreError]);

  // Khôi phục snapshot thành revision mới qua Save chung
  const restore = useCallback(
    async (
      sourceRevision: number,
      baseRevision: number
    ): Promise<DocumentSpec> => {
      setIsRestoring(true);
      setRestoreError(null);
      setRestoreErrorCode(null);

      try {
        const restoredSpec = await api.restore(
          projectId,
          sourceRevision,
          baseRevision
        );
        // Làm mới lịch sử sau khi restore thành công để có revision mới
        await loadInitial(true);
        return restoredSpec;
      } catch (err: unknown) {
        const code = err instanceof VersionAPIError ? err.code : "error";
        let msg =
          err instanceof Error
            ? err.message
            : "Khôi phục phiên bản thất bại. Vui lòng thử lại.";
        if (err instanceof VersionAPIError && err.status === 422) {
          msg =
            err.message ||
            "Không thể khôi phục: Một số thuộc tính trên bản nháp hiện tại đang bị khóa. Hãy mở khóa phần tử trước khi khôi phục.";
        }
        setRestoreError(msg);
        setRestoreErrorCode(code);
        throw err;
      } finally {
        setIsRestoring(false);
      }
    },
    [api, loadInitial, projectId]
  );

  // Tự động load khi mount hoặc khi projectId/userId thay đổi
  useEffect(() => {
    if (!autoLoad || !projectId) return;

    let isMounted = true;
    const controller = new AbortController();
    abortControllerRef.current = controller;

    const executeFetch = async () => {
      const cached = versionCache.get(userId, projectId);
      if (cached && cached.versions.length > 0) {
        if (!isMounted) return;
        setVersions(cached.versions);
        setHasMore(cached.hasMore);
        return;
      }

      setLoading(true);
      setError(null);
      setErrorCode(null);

      try {
        const response = await api.list(
          projectId,
          { limit: pageSize, offset: 0 },
          controller.signal
        );
        if (!isMounted) return;
        setVersions(response.items);
        const canLoadMore = response.items.length === pageSize;
        setHasMore(canLoadMore);
        versionCache.set(userId, projectId, {
          versions: response.items,
          hasMore: canLoadMore,
          offset: response.items.length,
          snapshots:
            versionCache.get(userId, projectId)?.snapshots ?? new Map(),
        });
      } catch (err: unknown) {
        if (!isMounted) return;
        if (err instanceof DOMException && err.name === "AbortError") return;
        const msg =
          err instanceof Error
            ? err.message
            : "Không thể tải danh sách phiên bản.";
        const code = err instanceof VersionAPIError ? err.code : "error";
        setError(msg);
        setErrorCode(code);
      } finally {
        if (isMounted) setLoading(false);
      }
    };

    void executeFetch();

    return () => {
      isMounted = false;
      controller.abort();
    };
  }, [api, autoLoad, pageSize, projectId, userId]);

  return {
    versions,
    loading,
    loadingMore,
    hasMore,
    error,
    errorCode,
    selectedRevision,
    previewSpec,
    loadingPreview,
    previewError,
    isRestoring,
    restoreError,
    restoreErrorCode,
    clearRestoreError,
    loadInitial,
    loadMore,
    refresh,
    selectRevision,
    closePreview,
    restore,
  };
}

export type VersionHistoryControls = ReturnType<typeof useVersionHistory>;
