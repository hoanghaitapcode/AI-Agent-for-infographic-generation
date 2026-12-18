import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import { sessionIdentity } from "@/features/auth/session-identity";
import { getLatestImageGeneration, imageAPI } from "@/features/images/api";
import { APIError } from "@/lib/api/client";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { withIllustration, type DocumentPersistence } from "../persistence";

type Status = "pending" | "failed" | "changed" | "offline" | "history" | "expired";

export function IllustrationSync({ projectId, artifactId, epoch, store }: {
  projectId: string; artifactId: string; epoch: number; store: DocumentPersistence;
}) {
  const t = useTranslations("editor.illustration");
  const [status, setStatus] = useState<Status>("pending");
  const [asset, setAsset] = useState("");
  const [attempt, retry] = useState(0);

  useEffect(() => {
    const scope = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    let jobId: string | undefined;
    let misses = 0;
    const active = () => !scope.signal.aborted && sessionIdentity.getSnapshot().epoch === epoch;
    const unsubscribe = sessionIdentity.subscribe(() => { if (!active()) scope.abort(); });
    async function check() {
      if (!active()) return;
      const signal = AbortSignal.any([scope.signal, AbortSignal.timeout(REQUEST_TIMEOUT_MS)]);
      try {
        const job = jobId ? await imageAPI.getJobStatus(jobId, signal)
          : (await getLatestImageGeneration(projectId, artifactId, signal)).job;
        if (!active()) return;
        if (!job || job.projectId !== projectId || job.artifactId !== artifactId ||
            job.targetId !== "mcp-illustration" || !job.idempotencyKey?.startsWith("mcp:") ||
            (jobId && job.jobId !== jobId)) {
          if (++misses >= 3) return setStatus("offline");
        } else {
          jobId = job.jobId;
          if (job.status === "failed" || job.status === "cancelled") return setStatus("failed");
          if (job.status === "succeeded") {
            if (!job.resultAssetId) return setStatus("offline");
            const result = await store.syncIllustration(job.resultAssetId, job.baseRevision, signal);
            if (!active() || result === "attached") return;
            if (result === "history") setAsset(job.resultAssetId);
            if (result !== "busy") return setStatus(result);
          }
        }
        timer = setTimeout(check, 2000);
      } catch (error) {
        if (active()) setStatus(error instanceof APIError && error.status === 401 ? "expired" : "offline");
      }
    }
    void check();
    return () => { unsubscribe(); clearTimeout(timer); scope.abort(); };
  }, [projectId, artifactId, store, epoch, attempt]);

  function insert() {
    const draft = store.snapshot().draft;
    const next = draft && withIllustration(draft, asset);
    if (next && sessionIdentity.getSnapshot().epoch === epoch) store.updateDraft(next);
  }

  return <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-4 py-3 text-sm">
    <span role="status">{t(status)}</span>
    {status === "history" && <button type="button" className="min-h-11 rounded-md border px-3 font-semibold" onClick={insert}>{t("insert")}</button>}
    {status === "offline" && <button type="button" className="min-h-11 rounded-md border px-3 font-semibold"
      onClick={() => { setStatus("pending"); retry(n => n + 1); }}>{t("retry")}</button>}
  </div>;
}
