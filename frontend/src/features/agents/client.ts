// All requests use the existing same-origin Next.js -> Go API rewrite.
export type AgentId = "codex" | "gemini" | "claude" | "openai-oauth";
export type OutputMode = "auto" | "vector" | "imagegen";
export type Message = { role: "user" | "assistant"; content: string };
export type Option = { id: string; label?: string; name?: string; enabled?: boolean; reasoningOptions?: Option[]; serviceTierOptions?: Option[] };
export type CliStatus = {
  agent: string; installed: boolean; authenticated: boolean | null; loginCommand: string; loginPending?: boolean; version?: string;
  info?: { version?: string; models?: Option[]; reasoningOptions?: Option[]; diagnostics?: { message: string }[]; transport?: string };
};
export type AgentStatus = {
  cli: CliStatus[];
  openai: { connected: boolean; planEnabled: boolean; email: string | null; connectionId?: string; lastAuthError?: { code: string; message: string }; retryAvailable?: boolean };
  capabilities: { sandbox: string; skills: Option[]; imageTool: boolean };
};
export type WorkspaceFile = { path: string; size: number; kind: "image" | "html" | "file"; modifiedAt?: number; sourcePath?: string };
export type ChatResult = { answer: string; artifacts?: WorkspaceFile[]; warnings?: string[] };
export type Progress =
  | { type: "delta"; text: string }
  | { type: "status"; label: string; attempt?: number; maxAttempts?: number; remainingSeconds?: number }
  | { type: "tool"; id: string; name: string; state: "running" | "completed" | "failed"; detail?: string }
  | { type: "plan"; steps: { step: string; status: string }[] }
  | { type: "usage"; inputTokens?: number; outputTokens?: number; cachedInputTokens?: number; scope?: string };
export type ChatRequest = {
  agent: AgentId; chatId: string; messages: Message[]; skill: boolean; skillId?: string;
  outputMode?: OutputMode;
  connectionId?: string;
  continueAcrossConnection?: boolean;
  restartThread?: boolean;
  model?: string; reasoning?: string; serviceTier?: string; attachments?: string[];
};
export function visibleWorkspaceFile(path:string){
  const parts=path.toLowerCase().split("/");
  if(parts.some(p=>!p||p.startsWith(".")||p.includes("\\")||p.includes(":")))return false;
  if(parts.length===1)return /\.(png|jpe?g|webp|gif|svg|html?|pdf|pptx|docx|xlsx|csv|txt|md|json|zip)$/i.test(path);
  if(parts[0]!=="artifacts"&&parts[0]!=="uploads")return false;
  if(parts[0]==="uploads"&&parts.length===2)return true;
  const internal=new Set(["preview","profile","render-profiles","cache","code cache","gpucache","temp","tmp","node_modules","__pycache__"]);
  return !parts.slice(1,-1).some(p=>internal.has(p))&&!["lock","log","log.old","singletonlock","singletoncookie","singletonsocket"].includes(parts.at(-1)!);
}
export class AgentStreamError extends Error {
  constructor(message:string,readonly code?:string){super(message);}
}
export const codexMode = (agent: AgentId) => agent === "codex" || agent === "openai-oauth";
const endpoint = (path: string) => "/api/agents" + path.slice("/api".length);

export async function agentRequest<T>(path: string, data?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch(endpoint(path), {
    method: data === undefined ? "GET" : "POST",
    headers: data === undefined ? { Accept: "application/json" } : { "Content-Type": "application/json", Accept: "application/json" },
    body: data === undefined ? undefined : JSON.stringify(data),
    credentials: "same-origin", mode: "same-origin", cache: "no-store", redirect: "error", signal,
  });
  const result = await response.json();
  if (!response.ok) throw new Error(typeof result.error === "string" ? result.error : result.error?.message || "Agent request failed.");
  return result as T;
}
export async function chat(request: ChatRequest, signal: AbortSignal, onProgress: (progress: Progress) => void): Promise<ChatResult> {
  if (!codexMode(request.agent)) return agentRequest("/api/chat", request, signal);
  const browserSVG = typeof document !== "undefined" && typeof HTMLCanvasElement !== "undefined";
  const response = await fetch(endpoint("/api/chat"), {
    method: "POST", headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
    body: JSON.stringify({...request,browserSVG}), credentials: "same-origin", mode: "same-origin", cache: "no-store", redirect: "error", signal,
  });
  if (!response.ok) {
    const result = await response.json();
    throw new Error(typeof result.error === "string" ? result.error : result.error?.message || "Agent request failed.");
  }
  if (!response.body) throw new Error("No response stream.");
  const result = await readAgentStream(response.body, onProgress);
  // The SVG source is already complete and the model turn has ended.
  // Rasterize in the existing browser, without another AI request or
  // requiring a headless browser process.
  if (browserSVG && request.outputMode!=="imagegen" && result.artifacts?.length && !signal.aborted) {
    const artifacts=[...result.artifacts], warnings=[...(result.warnings??[])];
    const sources=artifacts.filter(f=>/\.svg$/i.test(f.path)&&!artifacts.some(a=>/\.png$/i.test(a.path)&&(a.sourcePath===f.path||a.path.replace(/\.png$/i,"")===f.path.replace(/\.svg$/i,""))));
    if(sources.length>4)warnings.push("More SVG source files are available; use Export PNG from their preview.");
    for(const source of sources.slice(0,4)) {
      if(signal.aborted)break;
      onProgress({type:"status",label:"exporting_png"});
      try {artifacts.push(await exportSVGInBrowser(request.chatId,source,signal));}
      catch(e){warnings.push("PNG export unavailable for "+source.path+"; the SVG source remains available. "+(e instanceof Error?e.message:""));}
    }
    return {...result,artifacts,...(warnings.length?{warnings}:{})};
  }
  return result;
}
/** Preserve split UTF-8 / SSE frames, requiring an explicit final result. */
export async function readAgentStream(body: ReadableStream<Uint8Array>, onProgress: (progress: Progress) => void, deadlines={idleMs:150_000,reconnectMs:35_000}): Promise<ChatResult> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let reconnectUntil=0;
  const nextFrame=async()=>{
    // Independently bound a stuck proxy/old backend. Token usage frames do
    // not extend a reconnect episode.
    const reconnectRemaining=reconnectUntil?Math.max(0,reconnectUntil-Date.now()):Infinity;
    const reconnecting=reconnectRemaining<=deadlines.idleMs;
    const ms=Math.min(deadlines.idleMs,reconnectRemaining);
    const error=new AgentStreamError(
      reconnecting?"The model connection did not recover. The request was stopped; retry in the same chat later.":"The agent stopped responding. The request was stopped; retry in the same chat.",
      reconnecting?"reconnect_timeout":"stream_timeout");
    if(ms<=0)throw error;
    let timer:ReturnType<typeof setTimeout>|undefined;
    try {
      return await Promise.race([reader.read(),new Promise<never>((_,reject)=>{timer=setTimeout(()=>reject(error),ms);})]);
    } finally {if(timer!==undefined)clearTimeout(timer);}
  };
  try {
    for (;;) {
      const { value, done } = await nextFrame();
      buffer += decoder.decode(value, { stream: !done });
      if (buffer.length > 8_000_000) throw new Error("Agent response exceeded the stream limit.");
      let match: RegExpExecArray | null;
      while ((match = /\r?\n\r?\n/.exec(buffer))) {
        const block = buffer.slice(0, match.index);
        buffer = buffer.slice(match.index + match[0].length);
        const lines = block.split(/\r?\n/);
        const event = lines.find(line => line.startsWith("event:"))?.slice(6).trim();
        const raw = lines.filter(line => line.startsWith("data:")).map(line => line.slice(5).replace(/^ /, "")).join("\n");
        if (!raw) continue;
        const payload = JSON.parse(raw);
        if (event === "progress") {
          if(payload.type==="status"&&payload.label==="reconnecting"){
            if(!reconnectUntil)reconnectUntil=Date.now()+deadlines.reconnectMs;
          }else if((payload.type==="status"&&payload.label==="running")||(payload.type==="delta"&&payload.text)||payload.type==="tool"){
            reconnectUntil=0;
          }
          onProgress(payload);
        }
        if (event === "error") throw new AgentStreamError(payload.error || "Agent request failed.",payload.code);
        if (event === "end") {
          if (typeof payload.answer !== "string") throw new Error("Invalid agent response.");
          return {answer:payload.answer,...(Array.isArray(payload.artifacts)?{artifacts:payload.artifacts}:{}),...(Array.isArray(payload.warnings)?{warnings:payload.warnings}:{})};
        }
      }
      if (done) throw new Error("Agent stream ended before completion.");
    }
  } finally {
    // Do not await a potentially stuck transport's cancellation handshake.
    void reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
export const workspacePath = (chatId: string) => "/api/workspace?" + new URLSearchParams({ chatId });
export const workspaceFileUrl = (chatId: string, path: string, preview = false, revision?: number) => endpoint("/api/workspace/file?" + new URLSearchParams({ chatId, path, preview: preview ? "1" : "0", ...(revision!==undefined?{v:String(revision)}:{}) }));
export async function downloadWorkspaceFile(chatId: string, file: WorkspaceFile) {
  const response = await fetch(workspaceFileUrl(chatId, file.path), { credentials: "same-origin", mode: "same-origin", redirect: "error" });
  if (!response.ok) throw new Error("Unable to download file.");
  const url = URL.createObjectURL(await response.blob());
  const anchor = document.createElement("a");
  anchor.href = url; anchor.download = file.path.split("/").at(-1) || "artifact"; anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
export function fileBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1]);
    reader.onerror = reject;
    reader.readAsDataURL(file);
  });
}

/**
 * Render an SVG as an image (never inject markup into the app DOM). External
 * SVG resources and scripting cannot execute in the image context. The Go API
 * validates the unchanged source, dimensions and PNG before saving.
 */
export async function exportSVGInBrowser(chatId:string,source:WorkspaceFile,signal?:AbortSignal):Promise<WorkspaceFile>{
  if(!/\.svg$/i.test(source.path)||source.modifiedAt===undefined)throw new Error("SVG source revision is unavailable. Refresh the artifact.");
  const deadline=AbortSignal.timeout(20_000);
  const abort=signal?AbortSignal.any([signal,deadline]):deadline;
  const response=await fetch(workspaceFileUrl(chatId,source.path,true,source.modifiedAt),{credentials:"same-origin",mode:"same-origin",signal:abort,cache:"no-store",redirect:"error"});
  if(!response.ok)throw new Error("Unable to read SVG source.");
  const data=await response.blob();
  if(data.size>8*1024*1024||data.size!==source.size)throw new Error("SVG source changed or is too large.");
  const markup=await data.text();
  // Parse only inert XML to determine the source's intended dimensions.
  if(/<!DOCTYPE|<!ENTITY/i.test(markup))throw new Error("SVG external entities are not supported.");
  const root=new DOMParser().parseFromString(markup,"image/svg+xml").documentElement;
  if(root.localName!=="svg"||root.querySelector("parsererror"))throw new Error("Invalid SVG source.");
  const view=(root.getAttribute("viewBox")??"").trim().split(/[ ,]+/).map(Number);
  const dim=(key:string,index:number,fallback:number)=>{
    const raw=(root.getAttribute(key)??"").trim().replace(/px$/i,"");
    const n=/^[-+]?(?:\d*\.)?\d+(?:e[-+]?\d+)?$/i.test(raw)?Number(raw):0;
    return Math.ceil(n>0?n:view.length===4&&view[index]>0?view[index]:fallback);
  };
  const width=dim("width",2,1080),height=dim("height",3,1200);
  if(!Number.isFinite(width)||!Number.isFinite(height)||width<1||height<1||width>8192||height>8192||width*height>24_000_000)throw new Error("SVG dimensions exceed PNG export limits.");
  const url=URL.createObjectURL(new Blob([markup],{type:"image/svg+xml"}));
  try{
    const img=new Image();
    await new Promise<void>((resolve,reject)=>{
      const cleanup=()=>{abort.removeEventListener("abort",cancel);img.onload=null;img.onerror=null;};
      const cancel=()=>{cleanup();img.src="";reject(new Error("SVG export timed out or was cancelled."));};
      if(abort.aborted){cancel();return;}
      abort.addEventListener("abort",cancel,{once:true});
      img.onload=()=>{cleanup();resolve();};
      img.onerror=()=>{cleanup();reject(new Error("Browser could not decode SVG."));};
      img.src=url;
    });
    if(abort.aborted)throw new Error("SVG export cancelled.");
    const canvas=document.createElement("canvas");canvas.width=width;canvas.height=height;
    const ctx=canvas.getContext("2d");if(!ctx)throw new Error("Browser canvas is unavailable.");
    ctx.drawImage(img,0,0,width,height);
    const png=await new Promise<Blob>((resolve,reject)=>{
      const cancel=()=>reject(new Error("PNG export timed out."));
      if(abort.aborted){cancel();return;}
      abort.addEventListener("abort",cancel,{once:true});
      try{canvas.toBlob(blob=>{abort.removeEventListener("abort",cancel);if(blob)resolve(blob);else reject(new Error("Browser could not create PNG."));},"image/png");}
      catch(e){abort.removeEventListener("abort",cancel);reject(e);}
    });
    if(png.size>10*1024*1024)throw new Error("PNG exceeds upload limit.");
    const base64=await fileBase64(new File([png],"export.png",{type:"image/png"}));
    const result=await agentRequest<{file:WorkspaceFile}>("/api/workspace/render/browser",{chatId,path:source.path,modifiedAt:source.modifiedAt,size:source.size,base64},abort);
    return result.file;
  }finally{URL.revokeObjectURL(url);}
}
export async function exportWorkspacePng(chatId:string,source:WorkspaceFile):Promise<WorkspaceFile>{
  if(/\.svg$/i.test(source.path)){try{return await exportSVGInBrowser(chatId,source);}catch{/* Go Chromium fallback for manual exports. */}}
  const result=await agentRequest<{file:WorkspaceFile}>("/api/workspace/render",{chatId,path:source.path},AbortSignal.timeout(50_000));
  return result.file;
}
