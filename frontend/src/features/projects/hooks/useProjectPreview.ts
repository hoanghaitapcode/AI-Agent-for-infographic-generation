import { useEffect, useRef, useState } from "react";
import { documentAPI } from "@/features/editor/api/documents";
import type { DocumentSpec } from "@/features/editor/types";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { THUMBNAIL_ROOT_MARGIN } from "../constants";

export function useProjectPreview(projectId: string, updatedAt: string) {
  const ref = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  const [spec, setSpec] = useState<DocumentSpec | null>(null);
  const [failed, setFailed] = useState(false);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    if (!ref.current) return;
    if (!("IntersectionObserver" in window)) { setVisible(true); return; }
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) { setVisible(true); observer.disconnect(); }
    }, { rootMargin: THUMBNAIL_ROOT_MARGIN });
    observer.observe(ref.current);
    return () => observer.disconnect();
  }, []);
  useEffect(() => {
    if (!visible) return;
    let active = true;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    setFailed(false); setSpec(null);
    documentAPI.load(projectId, controller.signal).then(value => {
      if (active && !controller.signal.aborted) setSpec(value);
    }).catch(() => {
      if (active) setFailed(true);
    }).finally(() => clearTimeout(timer));
    return () => { active = false; };
  }, [projectId, updatedAt, visible, retry]);
  return { ref, spec, failed, retry: () => setRetry(value => value + 1) };
}
