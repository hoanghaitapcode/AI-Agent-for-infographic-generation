"use client";

import { useEffect, useRef, useState } from "react";
import { listImageVersions, type ImageVersion } from "@/features/images/api";

function mergeVersions(current: ImageVersion[], incoming: ImageVersion[]) {
  const items = new Map(current.map(item => [item.versionId, item]));
  incoming.forEach(item => items.set(item.versionId, item));
  return Array.from(items.values()).sort((a, b) => a.versionNumber - b.versionNumber);
}

export function useImageVersions(projectId: string, artifactId: string | undefined, sessionScope: number | null, completedVersionId?: string, completedEditVersionId?: string) {
  const scope = JSON.stringify([projectId, artifactId, sessionScope]);
  const [stateScope, setStateScope] = useState(scope);
  const [items, setItems] = useState<ImageVersion[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [nextBefore, setNextBefore] = useState<number | null>(null);
  const [settledLatest, setSettledLatest] = useState<string | null>(null);
  const [loadingOlder, setLoadingOlder] = useState<string | null>(null);
  const [failure, setFailure] = useState<{ key: string; page: "latest" | "older" } | null>(null);
  const [retry, setRetry] = useState(0);
  const latestKey = JSON.stringify([scope, completedVersionId, completedEditVersionId, retry]);
  const request = useRef<AbortController | null>(null);

  if (stateScope !== scope) {
    setStateScope(scope);
    setItems([]);
    setSelectedId(null);
    setNextBefore(null);
    setSettledLatest(null);
    setLoadingOlder(null);
    setFailure(null);
  }

  useEffect(() => {
    if (!artifactId || sessionScope === null) return;
    const controller = new AbortController();
    request.current = controller;
    void listImageVersions(projectId, artifactId, null, controller.signal).then(page => {
      if (controller.signal.aborted) return;
      setItems(current => mergeVersions(current, page.items));
      setNextBefore(page.nextBefore);
      setFailure(null);
    }).catch(() => {
      if (!controller.signal.aborted) setFailure({ key: latestKey, page: "latest" });
    }).finally(() => {
      if (request.current !== controller) return;
      request.current = null;
      setSettledLatest(latestKey);
      setLoadingOlder(null);
    });
    return () => {
      request.current?.abort();
      request.current = null;
    };
  }, [projectId, artifactId, sessionScope, latestKey]);

  async function loadOlder() {
    if (!artifactId || sessionScope === null || nextBefore === null || settledLatest !== latestKey || request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setLoadingOlder(latestKey);
    setFailure(null);
    try {
      const page = await listImageVersions(projectId, artifactId, nextBefore, controller.signal);
      if (controller.signal.aborted) return;
      setItems(current => mergeVersions(current, page.items));
      setNextBefore(page.nextBefore);
    } catch {
      if (!controller.signal.aborted) setFailure({ key: latestKey, page: "older" });
    } finally {
      if (request.current === controller) {
        request.current = null;
        setLoadingOlder(null);
      }
    }
  }

  const latest = items.at(-1);
  const selected = items.find(item => item.versionId === selectedId) ?? latest;
  const loading = Boolean(artifactId && sessionScope !== null && (settledLatest !== latestKey || loadingOlder === latestKey));
  const error = !loading && failure?.key === latestKey ? failure.page : null;
  return {
    items, selected, loading, error, hasOlder: nextBefore !== null, loadOlder,
    select: (id: string, pin: boolean) => setSelectedId(!pin && id === latest?.versionId ? null : id),
    retry: () => setRetry(value => value + 1),
  };
}
