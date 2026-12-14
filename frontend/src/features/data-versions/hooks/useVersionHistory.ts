"use client";

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import type { DocumentSpec } from "../../editor/types";
import { versionAPI, VersionAPIError } from "../api";
import { versionCache } from "../cache";
import type { VersionAPI, VersionSummary } from "../types";
import { createTimedRequest } from "@/lib/api/request";

export interface UseVersionHistoryOptions {
  projectId: string;
  userId?: string;
  artifactId?: string | null;
  documentId?: string;
  sessionEpoch?: number;
  api?: VersionAPI;
  pageSize?: number;
  autoLoad?: boolean;
}

export function useVersionHistory({
  projectId,
  userId = "",
  artifactId = null,
  documentId,
  sessionEpoch = 0,
  api = versionAPI,
  pageSize = 20,
  autoLoad = true,
}: UseVersionHistoryOptions) {
  const activeEpoch = useSyncExternalStore(versionCache.subscribeSession, versionCache.getSessionEpoch, () => 0);
  const available = Boolean(userId && projectId && sessionEpoch === activeEpoch);
  const cacheScope = useMemo(() => ({ userId, projectId, artifactId, sessionEpoch }), [userId, projectId, artifactId, sessionEpoch]);
  // Hydrate the browser cache in an effect so SSR and the first client render agree.
  const [versions, setVersions] = useState<VersionSummary[]>([]);
  const [loading, setLoading] = useState(Boolean(autoLoad && projectId));
  const [loadingMore, setLoadingMore] = useState(false);
  const [hasMore, setHasMore] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [errorCode, setErrorCode] = useState<string | null>(null);

  // Snapshot preview state - hoàn toàn tách biệt với editor draft
  const [selectedRevision, setSelectedRevision] = useState<number | null>(null);
  const [previewSpec, setPreviewSpec] = useState<DocumentSpec | null>(null);
  const [loadingPreview, setLoadingPreview] = useState(false);
  const [previewError, setPreviewError] = useState<string | null>(null);
  const [previewErrorCode, setPreviewErrorCode] = useState<string | null>(null);

  // Restore state
  const [isRestoring, setIsRestoring] = useState(false);
  const [restoreError, setRestoreError] = useState<string | null>(null);
  const [restoreErrorCode, setRestoreErrorCode] = useState<string | null>(null);

  const pendingRequests = useRef(new Set<ReturnType<typeof createTimedRequest>>());
  const beginRequest = useCallback(() => {
    const request = createTimedRequest();
    pendingRequests.current.add(request);
    return { signal: request.signal, finish: () => {
      request.finish();
      pendingRequests.current.delete(request);
    } };
  }, []);
  const mounted = useRef(false);
  const lifetime = useRef(0);
  const listRequest = useRef(0);
  const previewRequest = useRef(0);
  const pageRequest = useRef<AbortSignal | null>(null);
  const restoring = useRef(false);
  const [historyScope, setHistoryScope] = useState({ projectId, userId, artifactId, sessionEpoch, activeEpoch, api, pageSize, autoLoad });
  if (historyScope.activeEpoch !== activeEpoch || historyScope.artifactId !== artifactId || historyScope.sessionEpoch !== sessionEpoch || historyScope.projectId !== projectId || historyScope.userId !== userId || historyScope.api !== api || historyScope.pageSize !== pageSize || historyScope.autoLoad !== autoLoad) {
    setHistoryScope({ projectId, userId, artifactId, sessionEpoch, activeEpoch, api, pageSize, autoLoad });
    setVersions([]);
    setHasMore(false);
    setLoading(Boolean(autoLoad && projectId));
    setLoadingMore(false);
    setError(null);
    setErrorCode(null);
    setSelectedRevision(null);
    setPreviewSpec(null);
    setLoadingPreview(false);
    setPreviewError(null);
    setPreviewErrorCode(null);
    setIsRestoring(false);
    setRestoreError(null);
    setRestoreErrorCode(null);
  }

  // Resolve cache hits and remote reads through the same async result path.
  const readInitial = useCallback(
    async (bypassCache = false) => {
      if (!versionCache.isCurrent(cacheScope) || !mounted.current) return;
      const scope = lifetime.current;
      const id = ++listRequest.current;
      const isCurrent = () => versionCache.isCurrent(cacheScope) && mounted.current && scope === lifetime.current && id === listRequest.current;
      pageRequest.current = null;
      const request = beginRequest();

      const cached = bypassCache ? undefined : versionCache.get(cacheScope);
      const cacheHit = Boolean(cached);
      return (cacheHit
        ? Promise.resolve({ items: cached!.versions })
        : api.list(projectId, { limit: pageSize, offset: 0 }, request.signal)).then(response => {
        if (!isCurrent()) return;
        request.signal.throwIfAborted();

        setVersions(response.items);
        const canLoadMore = cacheHit ? cached!.hasMore : response.items.length === pageSize;
        setHasMore(canLoadMore);
        setError(null);
        setErrorCode(null);

        // Lưu vào cache theo phiên/tài khoản
        if (!cacheHit) versionCache.set(cacheScope, {
          versions: response.items,
          hasMore: canLoadMore,
          offset: response.items.length,
          snapshots:
            versionCache.get(cacheScope)?.snapshots ?? new Map(),
        });
      }).catch((err: unknown) => {
        if (!isCurrent()) return;
        const code = err instanceof VersionAPIError ? err.code : "error";
        setError(err instanceof Error ? err.message : "Version list load failed");
        setErrorCode(code);
      }).finally(() => {
        request.finish();
        if (isCurrent()) setLoading(false);
      });
    },
    [api, pageSize, projectId, cacheScope, beginRequest]
  );

  // Event-driven refreshes set pending state before starting the read.
  const loadInitial = useCallback((bypassCache = false) => {
    if (!projectId || !mounted.current) return Promise.resolve();
    setLoading(true);
    setLoadingMore(false);
    setError(null);
    setErrorCode(null);
    return readInitial(bypassCache);
  }, [projectId, readInitial]);

  // Hàm tải thêm trang tiếp theo (Load More pagination)
  const loadMore = useCallback(async () => {
    if (!versionCache.isCurrent(cacheScope) || !mounted.current || pageRequest.current || loading || loadingMore || !hasMore || !projectId) return;
    const scope = lifetime.current;
    const id = listRequest.current;
    const request = beginRequest();
    pageRequest.current = request.signal;
    const isCurrent = () => versionCache.isCurrent(cacheScope) && mounted.current && scope === lifetime.current && id === listRequest.current;

    setLoadingMore(true);
    setError(null);

    try {
      const offset = versions.length;
      const response = await api.list(
        projectId,
        { limit: pageSize, offset },
        request.signal
      );
      if (!isCurrent()) return;
      request.signal.throwIfAborted();

      const nextItems = [...versions, ...response.items];
      setVersions(nextItems);
      const canLoadMore = response.items.length === pageSize;
      setHasMore(canLoadMore);

      // Cập nhật cache
      const cached = versionCache.get(cacheScope);
      versionCache.set(cacheScope, {
        versions: nextItems,
        hasMore: canLoadMore,
        offset: nextItems.length,
        snapshots: cached?.snapshots ?? new Map(),
      });
    } catch (err: unknown) {
      if (!isCurrent()) return;
      const code = err instanceof VersionAPIError ? err.code : "error";
      setError(err instanceof Error ? err.message : "Version list load failed");
      setErrorCode(code);
    } finally {
      request.finish();
      if (pageRequest.current === request.signal) pageRequest.current = null;
      if (isCurrent()) setLoadingMore(false);
    }
  }, [api, hasMore, loading, loadingMore, pageSize, projectId, versions, cacheScope, beginRequest]);

  // Làm mới lịch sử (ví dụ sau khi Save) - CHỈ cập nhật danh sách version, không can thiệp draft
  const refresh = useCallback(async () => {
    await loadInitial(true);
  }, [loadInitial]);

  useEffect(() => versionCache.subscribeInvalidation(scope => {
    if (scope.userId === userId && scope.projectId === projectId && scope.artifactId === artifactId && scope.sessionEpoch === sessionEpoch) void loadInitial(true);
  }), [userId, projectId, artifactId, sessionEpoch, loadInitial]);

  // Xem trước một revision (Preview Snapshot)
  const selectRevision = useCallback(
    async (revision: number) => {
      if (!versionCache.isCurrent(cacheScope) || !mounted.current) return;
      const scope = lifetime.current;
      const id = ++previewRequest.current;
      const isCurrent = () => versionCache.isCurrent(cacheScope) && mounted.current && scope === lifetime.current && id === previewRequest.current;
      setSelectedRevision(revision);
      setPreviewError(null);
      setPreviewErrorCode(null);
      setPreviewSpec(null);

      // Kiểm tra cache snapshot
      const cachedSnapshot = versionCache.getSnapshot(
        cacheScope,
        revision
      );
      if (cachedSnapshot?.revision === revision && (!documentId || cachedSnapshot.documentId === documentId)) {
        setPreviewSpec(cachedSnapshot);
        setLoadingPreview(false);
        return;
      }

      setLoadingPreview(true);
      const request = beginRequest();
      try {
        const spec = await api.get(projectId, revision, request.signal);
        if (!isCurrent()) return;
        request.signal.throwIfAborted();
        if (spec.revision !== revision || (documentId && spec.documentId !== documentId)) {
          throw new VersionAPIError(0, "invalid_response", "The server returned a different document or revision.");
        }
        setPreviewSpec(spec);
        versionCache.setSnapshot(cacheScope, revision, spec);
      } catch (err: unknown) {
        if (!isCurrent()) return;
        const code = err instanceof VersionAPIError ? err.code : "error";
        setPreviewError(err instanceof Error ? err.message : "Snapshot load failed");
        setPreviewErrorCode(code);
        setPreviewSpec(null);
      } finally {
        request.finish();
        if (isCurrent()) setLoadingPreview(false);
      }
    },
    [api, projectId, documentId, cacheScope, beginRequest]
  );

  const clearRestoreError = useCallback(() => {
    setRestoreError(null);
    setRestoreErrorCode(null);
  }, []);

  // Đóng xem trước để quay lại draft hiện tại
  const closePreview = useCallback(() => {
    ++previewRequest.current;
    setLoadingPreview(false);
    setSelectedRevision(null);
    setPreviewSpec(null);
    setPreviewError(null);
    setPreviewErrorCode(null);
    clearRestoreError();
  }, [clearRestoreError]);

  // Khôi phục snapshot thành revision mới qua Save chung
  const restore = useCallback(
    async (
      sourceRevision: number,
      baseRevision: number
    ): Promise<DocumentSpec> => {
      if (!versionCache.isCurrent(cacheScope) || !mounted.current || restoring.current) throw new Error("A restore request is already pending or the editor has closed.");
      const scope = lifetime.current;
      const isCurrent = () => versionCache.isCurrent(cacheScope) && mounted.current && scope === lifetime.current;
      const request = beginRequest();
      restoring.current = true;
      setIsRestoring(true);
      setRestoreError(null);
      setRestoreErrorCode(null);

      try {
        const restoredSpec = await api.restore(
          projectId,
          sourceRevision,
          baseRevision,
          request.signal
        );
        if (!isCurrent()) throw new Error("Session or document changed during restore.");
        request.signal.throwIfAborted();
        // Làm mới lịch sử sau khi restore thành công để có revision mới
        versionCache.invalidateList(cacheScope);
        return restoredSpec;
      } catch (err: unknown) {
        if (!isCurrent()) throw err;
        const code = err instanceof VersionAPIError ? err.code : "error";
        setRestoreError(err instanceof Error ? err.message : "Restore failed");
        setRestoreErrorCode(code);
        throw err;
      } finally {
        request.finish();
        if (isCurrent()) { restoring.current = false; setIsRestoring(false); }
      }
    },
    [api, projectId, cacheScope, beginRequest]
  );

  // Tự động load khi mount hoặc khi projectId/userId thay đổi
  useEffect(() => {
    const requests = pendingRequests.current;
    const currentLifetime = lifetime;
    const currentListRequest = listRequest;
    const currentPreviewRequest = previewRequest;
    mounted.current = true;
    restoring.current = false;
    if (autoLoad && projectId) void readInitial();
    return () => {
      mounted.current = false;
      for (const request of requests) request.cancel();
      requests.clear();
      ++currentLifetime.current;
      ++currentListRequest.current;
      ++currentPreviewRequest.current;
      pageRequest.current = null;
    };
  }, [autoLoad, readInitial, projectId, activeEpoch]);

  return {
    versions: available ? versions : [],
    loading: available ? loading : false,
    loadingMore,
    hasMore,
    error: available ? error : null,
    errorCode: available ? errorCode : "unauthenticated",
    selectedRevision: available ? selectedRevision : null,
    previewSpec: available ? previewSpec : null,
    loadingPreview,
    previewError,
    previewErrorCode,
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
