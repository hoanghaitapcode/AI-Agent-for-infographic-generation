import { useEffect, useState } from "react";
import { imageAPI, type JobStatusResponse } from "../api";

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
  const [polling, setPolling] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);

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
    let timerId: ReturnType<typeof setInterval> | null = null;
    const controller = new AbortController();

    const fetchStatus = async () => {
      try {
        setPolling(true);
        const data = await api.getJobStatus(jobId, controller.signal);
        if (!isMounted) return;

        setJob(data);
        setError(null);
        if (onStatusUpdate) {
          onStatusUpdate(data);
        }

        if (isTerminalStatus(data.status)) {
          setPolling(false);
          if (timerId !== null) {
            clearInterval(timerId);
            timerId = null;
          }
        }
      } catch (err: unknown) {
        if (!isMounted || controller.signal.aborted) return;
        const msg = err instanceof Error ? err.message : "Lỗi khi kiểm tra trạng thái job.";
        setError(msg);
        setPolling(false);
        if (timerId !== null) {
          clearInterval(timerId);
          timerId = null;
        }
      }
    };

    // Initial fetch immediately
    void fetchStatus();

    // Schedule polling interval
    timerId = setInterval(() => {
      void fetchStatus();
    }, intervalMs);

    return () => {
      isMounted = false;
      controller.abort();
      if (timerId !== null) {
        clearInterval(timerId);
      }
      setPolling(false);
    };
  }, [jobId, enabled, intervalMs, api, onStatusUpdate]);

  return { job, polling, error, reset };
}
