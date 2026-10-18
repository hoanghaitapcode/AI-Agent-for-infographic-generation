import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { listProjects, deleteProject } from "../api";
import type { Project } from "../types";
import { PROJECT_PAGE_SIZE } from "../constants";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { ROUTES } from "@/lib/constants/routes";
import { APIError } from "@/lib/api/client";
import { useToast } from "@/components/ui/toast";

export function useProjects() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  const [moreError, setMoreError] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [hasMore, setHasMore] = useState(false);
  const [reload, setReload] = useState(0);
  const pageRequest = useRef<AbortController | null>(null);
  const version = useRef(0);
  const mounted = useRef(false);
  const offset = useRef(0);
  const notify = useToast();
  const router = useRouter();
  const redirectSession = useCallback((cause: unknown) => {
    if (cause instanceof APIError && cause.status === 401) router.replace(`${ROUTES.login}?next=${encodeURIComponent(ROUTES.projects)}`);
  }, [router]);
  const [listScope, setListScope] = useState({ reload, redirectSession });
  if (listScope.reload !== reload || listScope.redirectSession !== redirectSession) {
    setListScope({ reload, redirectSession });
    setLoading(true); setError(false); setMoreError(false); setLoadingMore(false);
  }

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    let active = true;
    version.current += 1;
    pageRequest.current = null;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    async function load() {
      try {
        const result = await listProjects({ limit: PROJECT_PAGE_SIZE, offset: 0 }, controller.signal);
        if (!active) return;
        controller.signal.throwIfAborted();
        setProjects(result.items); offset.current = result.items.length; setHasMore(result.items.length === PROJECT_PAGE_SIZE);
      } catch (cause) {
        if (!active) return;
        redirectSession(cause); setError(true);
      } finally { clearTimeout(timer); if (active) setLoading(false); }
    }
    void load();
    // Ignore obsolete reads on refresh/unmount. Their timeout still bounds the request;
    // refreshing the list must not cancel a separate delete operation.
    return () => { active = false; version.current += 1; pageRequest.current = null; };
  }, [reload, redirectSession]);

  async function loadMore() {
    if (pageRequest.current || !hasMore || loading) return;
    const currentVersion = version.current;
    const controller = new AbortController();
    pageRequest.current = controller;
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    setLoadingMore(true); setMoreError(false);
    const isCurrent = () => mounted.current && version.current === currentVersion;
    try {
      const result = await listProjects({ limit: PROJECT_PAGE_SIZE, offset: offset.current }, controller.signal);
      if (!isCurrent()) return;
      controller.signal.throwIfAborted();
      offset.current += result.items.length;
      setProjects(current => [...new Map([...current, ...result.items].map(item => [item.id, item])).values()]);
      setHasMore(result.items.length === PROJECT_PAGE_SIZE);
    } catch (cause) {
      if (!isCurrent()) return;
      redirectSession(cause); setMoreError(true);
    } finally {
      clearTimeout(timer);
      if (pageRequest.current === controller) pageRequest.current = null;
      if (isCurrent()) setLoadingMore(false);
    }
  }

  async function remove(id: string) {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    try {
      await deleteProject(id, controller.signal);
      if (!mounted.current) return;
      controller.signal.throwIfAborted();
      notify({ id: `project-delete:${id}`, kind: "success", message: "projects.dashboard.deleted" });
      setReload(value => value + 1);
    } catch (cause) {
      if (!mounted.current) return;
      redirectSession(cause); throw cause;
    } finally { clearTimeout(timer); }
  }
  return { projects, loading, error, moreError, loadingMore, hasMore, loadMore, remove, refresh: () => setReload(value => value + 1) };
}
