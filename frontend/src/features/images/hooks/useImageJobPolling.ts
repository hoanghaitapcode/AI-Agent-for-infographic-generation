import { useEffect, useRef, useState } from "react";
import { imageAPI, type JobStatusResponse } from "../api";
import { boundedImageRequest } from "../request-lifetime";

export type UseImageJobPollingOptions = {
  jobId: string | null;
  enabled: boolean;
  intervalMs?: number;
  api?: Pick<typeof imageAPI, "getJobStatus">;
  onStatusUpdate?: (job: JobStatusResponse) => void;
  context?: { projectId: string; targetId: string; baseRevision: number; artifactId?: string | null; idempotencyKey?: string };
};

export type UseImageJobPollingResult = {
  job: JobStatusResponse | null;
  polling: boolean;
  error: string | null;
  reset: () => void;
  checkStatus: () => void;
  stopTracking: () => void;
};

const isTerminalStatus = (status?: string) =>
  status === "succeeded" || status === "failed" || status === "cancelled";

export function useImageJobPolling({
  jobId,
  enabled,
  intervalMs = 1500,
  api = imageAPI,
  onStatusUpdate,
  context,
}: UseImageJobPollingOptions): UseImageJobPollingResult {
  const [job, setJob] = useState<JobStatusResponse | null>(null);
  const [polling, setPolling] = useState(Boolean(enabled && jobId));
  const [error, setError] = useState<string | null>(null);
  const [paused, setPaused] = useState(false);
  const [retry, setRetry] = useState(0);
  const projectId = context?.projectId, targetId = context?.targetId, baseRevision = context?.baseRevision;
  const artifactId = context?.artifactId, idempotencyKey = context?.idempotencyKey;
  const statusCallback = useRef(onStatusUpdate);
  useEffect(() => { statusCallback.current = onStatusUpdate; }, [onStatusUpdate]);
  const [pollScope, setPollScope] = useState({ jobId, enabled, intervalMs, api });
  if (pollScope.jobId !== jobId || pollScope.enabled !== enabled || pollScope.intervalMs !== intervalMs || pollScope.api !== api) {
    setPollScope({ jobId, enabled, intervalMs, api });
    setJob(null);
    setPolling(Boolean(enabled && jobId));
    setError(null);
    setPaused(false);
  }

  const reset = () => {
    setJob(null);
    setPolling(false);
    setError(null);
    setPaused(true);
  };

  useEffect(() => {
    if (!enabled || !jobId || paused) {
      return;
    }

    let isMounted = true;
    let timerId: ReturnType<typeof setTimeout> | undefined;
    const controller = new AbortController();
    const budget = setTimeout(() => {
      isMounted = false;
      clearTimeout(timerId);
      controller.abort("budget");
      setPolling(false); setError("budget");
    }, 180000);

    const fetchStatus = async () => {
      try {
        const data = await boundedImageRequest(10000, signal => api.getJobStatus(jobId, signal), controller.signal);
        if (!isMounted) return;
        if (data.jobId !== jobId || !["queued", "running", "succeeded", "failed", "cancelled"].includes(data.status) ||
            (projectId !== undefined && (data.projectId !== projectId || data.targetId !== targetId || data.baseRevision !== baseRevision)) ||
            (projectId !== undefined && ((data.artifactId !== undefined && data.artifactId !== artifactId) || (data.idempotencyKey !== undefined && data.idempotencyKey !== idempotencyKey))) ||
            (data.status === "succeeded" && (!data.resultAssetId || (projectId !== undefined && !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(data.resultAssetId))))) throw new Error("Invalid job response");

        setJob(data);
        setError(null);
        statusCallback.current?.(data);

        if (isTerminalStatus(data.status)) {
          clearTimeout(budget);
          setPolling(false);
        } else {
          // Schedule after settlement so slow requests cannot overlap.
          timerId = setTimeout(() => { void fetchStatus(); }, intervalMs);
        }
      } catch (err: unknown) {
        if (!isMounted) return;
        clearTimeout(budget);
        const status = err && typeof err === "object" && "status" in err ? err.status : undefined;
        setError(status === 401 ? "session" : status === 409 ? "conflict" : "statusFailed");
        setPolling(false);
      }
    };

    // Initial fetch immediately
    void fetchStatus();

    return () => {
      isMounted = false;
      clearTimeout(timerId);
      clearTimeout(budget);
      controller.abort("scope_changed");
    };
  }, [jobId, enabled, intervalMs, api, paused, retry, projectId, targetId, baseRevision, artifactId, idempotencyKey]);

  return { job: job?.jobId === jobId ? job : null, polling: enabled && Boolean(jobId) && polling, error, reset,
    checkStatus: () => { setPaused(false); setRetry(value => value + 1); setPolling(true); setError(null); },
    stopTracking: () => { setPaused(true); setPolling(false); setError("stopped"); } };
}
