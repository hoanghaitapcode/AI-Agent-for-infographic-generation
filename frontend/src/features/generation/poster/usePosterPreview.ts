import { useCallback, useEffect, useRef, useState } from "react";
import { defaultLoadAsset } from "@/features/data-versions/export/canvasRenderer";
import { canvasToBlob } from "@/features/data-versions/export/exportPng";
import type { DocumentSpec } from "@/features/editor/types";
import { renderPosterCanvas } from "./canvasRenderer";
import { renderPosterHTML } from "./htmlRenderer";
import { SAMPLE, SAMPLE_URL } from "./model";

const engines = { Canvas: renderPosterCanvas, "HTML/CSS": renderPosterHTML };
export type Renderer = keyof typeof engines;

async function load(id: string) {
  if (id !== SAMPLE) return defaultLoadAsset(id);
  const image = new Image();
  image.src = SAMPLE_URL;
  await image.decode();
  return image;
}

type Snapshot = { spec: DocumentSpec; renderer: Renderer; url?: string; error?: "overflow" | "render" };

export function usePosterPreview(spec: DocumentSpec, renderer: Renderer) {
  const [snapshot, setSnapshot] = useState<Snapshot>();
  const [retry, setRetry] = useState(0);
  const cache = useRef<{ id: string; image: HTMLImageElement } | null>(null);

  const loadAsset = useCallback(async (id: string) => {
    if (cache.current?.id === id) return cache.current.image;
    const image = await load(id);
    cache.current = { id, image };
    return image;
  }, []);

  useEffect(() => {
    let active = true;
    const timer = setTimeout(async () => {
      try {
        const canvas = await engines[renderer](spec, loadAsset);
        if (!active) return;
        const blob = await canvasToBlob(canvas);
        if (active) setSnapshot({ spec, renderer, url: URL.createObjectURL(blob) });
      } catch (error) {
        if (!active) return;
        const overflow = error instanceof Error && error.message === "text_overflow";
        setSnapshot(previous => ({ spec, renderer, error: overflow ? "overflow" : "render", url: overflow ? previous?.url : undefined }));
      }
    }, 90);
    return () => { active = false; clearTimeout(timer); };
  }, [spec, renderer, retry, loadAsset]);

  const url = snapshot?.url;
  useEffect(() => () => { if (url) URL.revokeObjectURL(url); }, [url]);
  const current = snapshot?.spec === spec && snapshot.renderer === renderer;
  return {
    loadAsset, url, ready: current && !snapshot.error && Boolean(url), error: current ? snapshot.error : undefined,
    retry() { cache.current = null; setSnapshot(undefined); setRetry(n => n + 1); },
  };
}
