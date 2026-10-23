import { renderHook, act } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useImageJobPolling } from "./useImageJobPolling";
import type { JobStatusResponse } from "../api";

describe("useImageJobPolling hook", () => {
  it("clears the previous job error and ignores late responses when switching jobs", async () => {
    let rejectOld: (error: Error) => void = () => {};
    let resolveNew: (job: JobStatusResponse) => void = () => {};
    const api = {
      getJobStatus: vi.fn()
        .mockImplementationOnce(() => new Promise<JobStatusResponse>((_, reject) => { rejectOld = reject; }))
        .mockRejectedValueOnce(new Error("Old job failed"))
        .mockImplementationOnce(() => new Promise<JobStatusResponse>(resolve => { resolveNew = resolve; })),
    };
    const { result, rerender } = renderHook(
      ({ jobId }) => useImageJobPolling({ jobId, enabled: true, api }),
      { initialProps: { jobId: "old-pending" } },
    );

    rerender({ jobId: "old-failed" });
    await act(async () => { await Promise.resolve(); });
    expect(result.current.error).toBe("statusFailed");

    rerender({ jobId: "new-job" });
    expect(result.current.error).toBeNull();
    expect(result.current.job).toBeNull();
    expect(result.current.polling).toBe(true);

    await act(async () => { rejectOld(new Error("Late failure")); });
    expect(result.current.error).toBeNull();
    expect(result.current.polling).toBe(true);

    await act(async () => {
      resolveNew({ jobId: "new-job", status: "succeeded", projectId: "proj-1", targetId: "elem-1",
        baseRevision: 1, resultAssetId: "33333333-3333-4333-8333-333333333333", createdAt: "2026-10-02T10:00:00Z", updatedAt: "2026-10-02T10:00:05Z" });
    });
    expect(result.current.job?.jobId).toBe("new-job");
    expect(result.current.polling).toBe(false);
  });

  it("polls job status until terminal state succeeded", async () => {
    let callCount = 0;
    const mockGetJobStatus = vi.fn().mockImplementation(async (): Promise<JobStatusResponse> => {
      callCount++;
      if (callCount === 1) {
        return {
          jobId: "job-1",
          status: "running",
          projectId: "proj-1",
          targetId: "elem-1",
          baseRevision: 1,
          createdAt: "2026-10-02T10:00:00Z",
          updatedAt: "2026-10-02T10:00:00Z",
        };
      }
      return {
        jobId: "job-1",
        status: "succeeded",
        projectId: "proj-1",
        targetId: "elem-1",
        baseRevision: 1,
        resultAssetId: "asset-99",
        assetUrl: "/api/v1/assets/asset-99",
        createdAt: "2026-10-02T10:00:00Z",
        updatedAt: "2026-10-02T10:00:05Z",
      };
    });

    const mockApi = {
      uploadAsset: vi.fn(),
      generateImage: vi.fn(),
      getJobStatus: mockGetJobStatus,
    };

    vi.useFakeTimers();

    const { result } = renderHook(() =>
      useImageJobPolling({
        jobId: "job-1",
        enabled: true,
        intervalMs: 500,
        api: mockApi,
      })
    );

    // Initial async tick
    await act(async () => {
      await Promise.resolve();
    });

    expect(result.current.job?.status).toBe("running");
    expect(result.current.polling).toBe(true);

    // Fast-forward interval
    await act(async () => {
      vi.advanceTimersByTime(500);
      await Promise.resolve();
    });

    expect(result.current.job?.status).toBe("succeeded");
    expect(result.current.job?.assetUrl).toBe("/api/v1/assets/asset-99");
    expect(result.current.polling).toBe(false);

    vi.useRealTimers();
  });

  it("cleans up timer on unmount", async () => {
    const mockGetJobStatus = vi.fn().mockResolvedValue({
      jobId: "job-1",
      status: "queued",
      projectId: "proj-1",
      targetId: "elem-1",
      baseRevision: 1,
      createdAt: "2026-10-02T10:00:00Z",
      updatedAt: "2026-10-02T10:00:00Z",
    });

    const mockApi = {
      uploadAsset: vi.fn(),
      generateImage: vi.fn(),
      getJobStatus: mockGetJobStatus,
    };

    vi.useFakeTimers();

    const { unmount } = renderHook(() =>
      useImageJobPolling({
        jobId: "job-1",
        enabled: true,
        intervalMs: 500,
        api: mockApi,
      })
    );

    await act(async () => {
      await Promise.resolve();
    });

    unmount();

    await act(async () => {
      vi.advanceTimersByTime(1500);
      await Promise.resolve();
    });

    expect(mockGetJobStatus).toHaveBeenCalledTimes(1);

    vi.useRealTimers();
  });
});
