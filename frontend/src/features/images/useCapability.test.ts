import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useCapability } from "./useCapability";
import type { CapabilitiesResponse } from "./api";

afterEach(cleanup);

const response = (mode: CapabilitiesResponse["providerMode"]): CapabilitiesResponse => ({
  providerMode: mode,
  imageGeneration: { available: mode !== "unavailable", providerMode: mode },
});

it("R12-T04: resolves ready with each server mode without inventing one", async () => {
  for (const mode of ["mock", "real", "unavailable"] as const) {
    cleanup();
    const { result } = renderHook(() => useCapability(async () => response(mode)));
    expect(result.current.status).toBe("loading");
    expect(result.current.providerMode).toBeUndefined();
    await waitFor(() => expect(result.current.status).toBe("ready"));
    expect(result.current.providerMode).toBe(mode);
  }
});

it("R12-T08: a fetch failure stays in error without defaulting mock or real", async () => {
  const { result } = renderHook(() =>
    useCapability(async () => {
      throw new Error("network down");
    })
  );
  await waitFor(() => expect(result.current.status).toBe("error"));
  expect(result.current.providerMode).toBeUndefined();
});

it("R12-T08: retry re-queries and can settle ready", async () => {
  let calls = 0;
  const { result } = renderHook(() =>
    useCapability(async () => {
      calls += 1;
      if (calls === 1) throw new Error("first call fails");
      return response("real");
    })
  );
  await waitFor(() => expect(result.current.status).toBe("error"));
  act(() => result.current.retry());
  await waitFor(() => expect(result.current.status).toBe("ready"));
  expect(result.current.providerMode).toBe("real");
  expect(calls).toBe(2);
});

it("treats an unknown payload shape as error, not a mode", async () => {
  const { result } = renderHook(() =>
    useCapability(async () => ({ providerMode: "banana" } as unknown as CapabilitiesResponse))
  );
  await waitFor(() => expect(result.current.status).toBe("error"));
  expect(result.current.providerMode).toBeUndefined();
});

it("ignores abort errors after unmount", () => {
  const fetcher = vi.fn(async (signal?: AbortSignal) => {
    await new Promise((resolve) => setTimeout(resolve, 10));
    signal?.throwIfAborted();
    return response("mock");
  });
  const { unmount } = renderHook(() => useCapability(fetcher));
  unmount();
  // No state update warnings expected; the aborted effect must not settle.
  expect(fetcher).toHaveBeenCalledTimes(1);
});

it("reuses the same capability scope after a panel unmount and remount", async () => {
  const fetcher = vi.fn(async () => response("mock"));
  const first = renderHook(() => useCapability(fetcher));
  await waitFor(() => expect(first.result.current.status).toBe("ready"));
  first.unmount();
  const next = renderHook(() => useCapability(fetcher));
  await waitFor(() => expect(next.result.current.status).toBe("ready"));
  expect(fetcher).toHaveBeenCalledTimes(1);
});
