import { useEffect, useRef, useState } from "react";
import { imageAPI, type JobStatusResponse } from "../api";
import { createTimedRequest } from "@/lib/api/request";

export type UseImageJobPollingOptions = {
  jobId: string | null;
  enabled: boolean;
  intervalMs?: number;
  api?: Pick<typeof imageAPI, "getJobStatus">;
  onStatusUpdate?: (job: JobStatusResponse) => void;
};

export type UseImageJobPollingResult = {
  job: JobStatusResponse | null;
  polling: boolean;
  error: string | null;
  reset: () => void;
};

const isTerminalStatus = (status?: string) =>
  status === "succeeded" || status === "failed" || status === "cancelled";

export function useImageJobPolling({
  jobId,
  enabled,
  intervalMs = 1000,
  api = imageAPI,
  onStatusUpdate,
}: UseImageJobPollingOptions): UseImageJobPollingResult {
  const [job, setJob] = useState<JobStatusResponse | null>(null);
  const [polling, setPolling] = useState(Boolean(enabled && jobId));
  const [error, setError] = useState<string | null>(null);
  const statusCallback = useRef(onStatusUpdate);
  useEffect(() => { statusCallback.current = onStatusUpdate; }, [onStatusUpdate]);
  const [pollScope, setPollScope] = useState({ jobId, enabled, intervalMs, api });
  if (pollScope.jobId !== jobId || pollScope.enabled !== enabled || pollScope.intervalMs !== intervalMs || pollScope.api !== api) {
    setPollScope({ jobId, enabled, intervalMs, api });
    setJob(null);
    setPolling(Boolean(enabled && jobId));
    setError(null);
  }

  const reset = () => {
    setJob(null);
    setPolling(false);
    setError(null);
  };

  useEffect(() => {
    if (!enabled || !jobId) {
      return;
    }

    let isMounted = true;
    let timerId: ReturnType<typeof setTimeout> | undefined;

    const fetchStatus = async () => {
      const request = createTimedRequest();
      try {
        const data = await api.getJobStatus(jobId, request.signal);
        if (!isMounted) return;
        request.signal.throwIfAborted();

        setJob(data);
        setError(null);
        statusCallback.current?.(data);

        if (isTerminalStatus(data.status)) {
          setPolling(false);
        } else {
          // Schedule after settlement so slow requests cannot overlap.
          timerId = setTimeout(() => { void fetchStatus(); }, intervalMs);
        }
      } catch (err: unknown) {
        if (!isMounted) return;
        const msg = err instanceof Error ? err.message : "Lỗi khi kiểm tra trạng thái job.";
        setError(msg);
        setPolling(false);
      } finally { request.finish(); }
    };

    // Initial fetch immediately
    void fetchStatus();

    return () => {
      isMounted = false;
      clearTimeout(timerId);
    };
  }, [jobId, enabled, intervalMs, api]);

  return { job: job?.jobId === jobId ? job : null, polling: enabled && Boolean(jobId) && polling, error, reset };
}
