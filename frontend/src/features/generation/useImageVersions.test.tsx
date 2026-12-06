import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { listImageVersions, type ImageVersion } from "@/features/images/api";
import { useImageVersions } from "./useImageVersions";

vi.mock("@/features/images/api", () => ({ listImageVersions: vi.fn() }));

const list = vi.mocked(listImageVersions);
const version = (versionNumber: number): ImageVersion => ({
  versionId: `v${versionNumber}`, versionNumber, parentVersionId: null, operation: "generate",
  assetId: `asset-${versionNumber}`, assetUrl: `/api/v1/assets/asset-${versionNumber}`, createdAt: "2026-01-01T00:00:00Z",
});

beforeEach(() => list.mockReset());

it("merges older and refreshed pages without replacing the explicitly viewed version", async () => {
  list.mockResolvedValueOnce({ items: [version(3), version(2)], nextBefore: 2 })
    .mockResolvedValueOnce({ items: [version(1)], nextBefore: null })
    .mockResolvedValueOnce({ items: [version(4), version(3)], nextBefore: 3 });
  const { result, rerender } = renderHook(({ completed }: { completed?: string }) =>
    useImageVersions("project", "artifact", 1, completed), { initialProps: {} });
  await waitFor(() => expect(result.current.selected?.versionId).toBe("v3"));
  await act(() => result.current.loadOlder());
  expect(list).toHaveBeenLastCalledWith("project", "artifact", 2, expect.any(AbortSignal));
  act(() => result.current.select("v1", true));
  rerender({ completed: "v4" });
  await waitFor(() => expect(result.current.items.map(item => item.versionNumber)).toEqual([1, 2, 3, 4]));
  expect(result.current.selected?.versionId).toBe("v1");
});

it("discards late responses from both a previous session and a previous artifact", async () => {
  const oldPage = Promise.withResolvers<Awaited<ReturnType<typeof listImageVersions>>>();
  const oldArtifact = Promise.withResolvers<Awaited<ReturnType<typeof listImageVersions>>>();
  list.mockReturnValueOnce(oldPage.promise).mockReturnValueOnce(oldArtifact.promise)
    .mockResolvedValueOnce({ items: [version(3)], nextBefore: null });
  const { result, rerender } = renderHook(({ artifact, session }) => useImageVersions("project", artifact, session), {
    initialProps: { artifact: "a", session: 1 },
  });
  rerender({ artifact: "a", session: 2 });
  rerender({ artifact: "b", session: 2 });
  await waitFor(() => expect(result.current.selected?.versionId).toBe("v3"));
  await act(async () => {
    oldPage.resolve({ items: [version(1)], nextBefore: null });
    oldArtifact.resolve({ items: [version(2)], nextBefore: null });
  });
  expect(list.mock.calls.slice(0, 2).every(call => call[3].aborted)).toBe(true);
  expect(result.current.items.map(item => item.versionId)).toEqual(["v3"]);
});
