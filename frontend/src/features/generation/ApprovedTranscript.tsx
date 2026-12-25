import { useEffect, useState } from "react";
import { imageAPI, type ApprovedCopy, type JobStatusResponse } from "@/features/images/api";
import { Button } from "@/components/ui/button";

export function copyForAsset(job: JobStatusResponse | undefined, asset: string, version?: string) {
  if (!job || job.status !== "succeeded" || job.resultAssetId !== asset ||
      (version && job.versionId !== version)) return undefined;
  return job.approvedCopy;
}

export function ApprovedTranscript({copy, vi}: {copy:ApprovedCopy; vi:boolean}) {
  const [result,setResult] = useState<"success"|"error">();
  const blocks = copy.sections.map(s=>[s.heading,...(s.textLabels??[])].filter(Boolean).join("\n")).filter(Boolean);
  async function copyText() {
    try {
      await navigator.clipboard.writeText([copy.title,...blocks].join("\n\n"));
      setResult("success");
    } catch { setResult("error"); }
  }
  return <details className="rounded-xl border border-border bg-background p-4 text-sm" data-testid="approved-copy">
    <summary className="cursor-pointer font-medium">{vi?"Đọc bản văn đã duyệt":"Read approved text"}</summary>
    <div className="mt-3 space-y-3 break-words">
      <p className="text-muted-foreground">{vi?"Bản duyệt":"Revision"} {copy.contentVersion} · {vi?"Chưa tự động đối chiếu với chữ trên ảnh.":"Image lettering has not been automatically verified."}</p>
      <h3 className="font-semibold text-base">{copy.title}</h3>
      {copy.sections.map((s,i)=><div key={i}>
        {s.heading && <h4 className="font-semibold">{s.heading}</h4>}
        {s.textLabels?.map((v,j)=><p key={j}>{v}</p>)}
      </div>)}
      <Button variant="outline" size="sm" type="button" onClick={copyText}>{vi?"Sao chép bản văn":"Copy text"}</Button>
      <p role="status">{result==="success"?(vi?"Đã sao chép":"Copied"):result==="error"?(vi?"Hãy chọn và sao chép văn bản thủ công.":"Select and copy the text manually."):""}</p>
    </div>
  </details>;
}

// Historical jobs are fetched through the same owner-scoped endpoint as the current job.
export function useApprovedCopy(asset:string, current?:JobStatusResponse, jobId?:string, version?:string) {
  const [historical,setHistorical]=useState<JobStatusResponse>();
  useEffect(()=>{
    if (!jobId || current?.jobId===jobId) return;
    const ctrl=new AbortController();
    imageAPI.getJobStatus(jobId,ctrl.signal).then(job=>{
      if(!ctrl.signal.aborted && job.jobId===jobId) setHistorical(job);
    }).catch(()=>{ /* Missing historical copy must never block the image. */ });
    return ()=>ctrl.abort();
  },[jobId,current?.jobId]);
  const job = jobId && current?.jobId!==jobId ? (historical?.jobId===jobId ? historical : undefined) : current;
  return copyForAsset(job,asset,version);
}
