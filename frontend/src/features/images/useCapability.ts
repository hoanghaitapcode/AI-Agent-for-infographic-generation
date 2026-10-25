"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { imageAPI, type CapabilitiesResponse } from "./api";

export type CapabilityMode = "mock" | "real" | "unavailable";

export type CapabilityState = {
  status: "loading" | "error" | "ready";
  /** Never defaulted: only set when the server answered with a known mode. */
  providerMode?: CapabilityMode;
  retry: () => void;
};

export type CapabilityFetcher = (
  signal?: AbortSignal
) => Promise<CapabilitiesResponse>;

type CapabilitySnapshot = {
  nonce: number;
  status: "loading" | "error" | "ready";
  providerMode?: CapabilityMode;
};

/**
 * Current image-provider capability from GET /api/v1/capabilities (R07).
 * Loading/error must NOT be presented as mock or real.
 */
export function useCapability(
  fetcher: CapabilityFetcher = (signal) => imageAPI.getCapabilities(signal)
): CapabilityState {
  const [state, setState] = useState<CapabilitySnapshot>({
    nonce: 0,
    status: "loading",
  });
  const fetcherRef = useRef(fetcher);

  useEffect(() => {
    fetcherRef.current = fetcher;
  });

  useEffect(() => {
    const controller = new AbortController();
    let alive = true;
    fetcherRef
      .current(controller.signal)
      .then((res) => {
        if (!alive) return;
        const mode = res.providerMode ?? res.imageGeneration?.providerMode;
        if (mode === "mock" || mode === "real" || mode === "unavailable") {
          setState((prev) => ({ ...prev, status: "ready", providerMode: mode }));
        } else {
          setState((prev) => ({ ...prev, status: "error", providerMode: undefined }));
        }
      })
      .catch((err: unknown) => {
        if (!alive || (err instanceof Error && err.name === "AbortError")) return;
        setState((prev) => ({ ...prev, status: "error", providerMode: undefined }));
      });
    return () => {
      alive = false;
      controller.abort();
    };
  }, [state.nonce]);

  const retry = useCallback(
    () =>
      setState((prev) => ({
        nonce: prev.nonce + 1,
        status: "loading",
        providerMode: undefined,
      })),
    []
  );

  return { status: state.status, providerMode: state.providerMode, retry };
}
