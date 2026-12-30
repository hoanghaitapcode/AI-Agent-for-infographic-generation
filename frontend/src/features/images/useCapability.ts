"use client";

import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { imageAPI, type CapabilitiesResponse } from "./api";
import { SessionReadCache } from "@/lib/api/session-read-cache";
import { sessionIdentity } from "@/features/auth/session-identity";
import type { ImageProvider } from "@/features/image-billing/model";
import { isImageProvider } from "@/features/image-billing/payload";

export type CapabilityMode = "mock" | "real" | "unavailable";

export type CapabilityState = {
  billing?: CapabilitiesResponse["billing"];
  layouts?: CapabilitiesResponse["imageGeneration"]["layouts"];
  styles?: CapabilitiesResponse["imageGeneration"]["styles"];
  status: "loading" | "error" | "ready";
  /** Never defaulted: only set when the server answered with a known mode. */
  providerMode?: CapabilityMode;
  byokProviders?: readonly ImageProvider[];
  imageEdit?: CapabilitiesResponse["imageEdit"];
  retry: () => void;
};

export type CapabilityFetcher = (
  signal?: AbortSignal
) => Promise<CapabilitiesResponse>;

type CapabilitySnapshot = {
  billing?: CapabilitiesResponse["billing"];
  layouts?: CapabilitiesResponse["imageGeneration"]["layouts"];
  styles?: CapabilitiesResponse["imageGeneration"]["styles"];
  epoch: number;
  nonce: number;
  status: "loading" | "error" | "ready";
  providerMode?: CapabilityMode;
  byokProviders?: readonly ImageProvider[];
  imageEdit?: CapabilitiesResponse["imageEdit"];
};

const capabilities = new SessionReadCache<CapabilitiesResponse>(30_000, 32);
const defaultFetcher: CapabilityFetcher = signal => imageAPI.getCapabilities(signal);

/**
 * Current image-provider capability from GET /api/v1/capabilities (R07).
 * Loading/error must NOT be presented as mock or real.
 */
export function useCapability(
  fetcher: CapabilityFetcher = defaultFetcher,
  cacheScope: object = fetcher === defaultFetcher ? imageAPI.getCapabilities : fetcher,
): CapabilityState {
  const { epoch } = useSyncExternalStore(sessionIdentity.subscribe, sessionIdentity.getSnapshot, sessionIdentity.getServerSnapshot);
  const [state, setState] = useState<CapabilitySnapshot>({
    epoch,
    nonce: 0,
    status: "loading",
  });
  const fetcherRef = useRef(fetcher);
  const key = useRef(cacheScope);
  if (state.epoch !== epoch) setState({ epoch, nonce: 0, status: "loading" });

  useEffect(() => {
    fetcherRef.current = fetcher;
  });

  useEffect(() => {
    let alive = true;
    capabilities.read(key.current, async signal => {
      const response = await fetcherRef.current(signal);
      const mode = response.providerMode ?? response.imageGeneration?.providerMode;
      if (mode !== "mock" && mode !== "real" && mode !== "unavailable") throw new Error("Invalid capabilities response");
      return response;
    })
      .then((res) => {
        if (!alive) return;
        const mode = res.providerMode ?? res.imageGeneration?.providerMode;
        if (mode === "mock" || mode === "real" || mode === "unavailable") {
          const advertised = res.imageGeneration?.byokProviders;
          const byokProviders = Array.isArray(advertised) ? advertised.filter(isImageProvider) : undefined;
          const edits = res.imageEdit;
          const imageEdit = typeof edits?.available === "boolean" ? {
            available: edits.available,
            defaults: edits.defaults,
            byokProviders: Array.isArray(edits.byokProviders) ? edits.byokProviders.filter(isImageProvider) : undefined,
          } : undefined;
          setState((prev) => ({ ...prev, status: "ready", billing: res.billing, providerMode: mode, byokProviders, imageEdit, styles: res.imageGeneration?.styles, layouts: res.imageGeneration?.layouts }));
        } else {
          setState((prev) => ({ ...prev, status: "error", providerMode: undefined, byokProviders: undefined, imageEdit: undefined, styles: undefined, layouts: undefined }));
        }
      })
      .catch((err: unknown) => {
        if (!alive || (err instanceof Error && err.name === "AbortError")) return;
        setState((prev) => ({ ...prev, status: "error", providerMode: undefined, byokProviders: undefined, imageEdit: undefined, styles: undefined, layouts: undefined }));
      });
    return () => {
      alive = false;
    };
  }, [state.nonce, epoch]);

  const retry = useCallback(
    () => {
      capabilities.delete(key.current);
      setState((prev) => ({
        ...prev,
        nonce: prev.nonce + 1,
        status: "loading",
        providerMode: undefined,
        byokProviders: undefined,
        imageEdit: undefined,
        styles: undefined, layouts: undefined,
      }));
    },
    []
  );

  return { status: state.status, billing: state.status === "ready" ? state.billing : undefined, providerMode: state.providerMode, byokProviders: state.byokProviders, imageEdit: state.imageEdit, styles: state.styles, layouts: state.layouts, retry };
}
