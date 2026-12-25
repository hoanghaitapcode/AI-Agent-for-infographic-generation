import { useEffect, useState, useEffectEvent } from "react";
import { boundedImageRequest } from "@/features/images/request-lifetime";
import type { AspectRatio } from "@/features/images/sizes";
import { sessionIdentity } from "@/features/auth/session-identity";
import { APIError, readJsonObject, requestJson } from "@/lib/api/client";

type Language = "vi" | "en";
type Detail = "brief" | "standard" | "detailed";
type Input = { prompt: string; source: string; language: Language; sourceOnly: boolean; aspect?: AspectRatio; detail?: Detail };
export type Item = { label: string; description: string; origin: "ai" | "source" | "user"; quote: string; excluded?: boolean };
export type Group = { relationship?: string; priority?: "high" | "medium" | "low"; heading: string; visual: string; kind: string; items: Item[]; excluded?: boolean };
export type Draft = { designIntent?: Record<string,string>; title: string; subtitle: string; hero: string; audience: string; goal: string; sections: Group[]; missing: string[] };
type Snapshot = { version: number; approved: boolean; input: Input; draft: Draft; targetCharacters?: number; suggestedCharacters?: { low?: number; high: number } };

function readSnapshot(raw: unknown) {
  const data = readJsonObject(raw);
  const draft = readJsonObject(data.draft);
  if (!Number.isSafeInteger(data.version) || (data.version && (typeof draft.title !== "string" ||
    !Array.isArray(draft.sections) || !Array.isArray(draft.missing) ||
    !draft.sections.every(group => group && Array.isArray(group.items))))) throw Error("Invalid draft");
  return data as Snapshot;
}

export function useContentReview(project: string, artifact: string | undefined, scope: number | null,
  locale: Language, prompt: string, setPrompt: (value: string) => void, aspect?: AspectRatio, restoreAspect?: (aspect: AspectRatio)=>void) {
  const path = "/api/v1/projects/" + project + "/artifacts/" + artifact + "/content";
  const [owner, setOwner] = useState(scope);
  const [step, setStep] = useState<"quick" | "describe" | "review" | "design" | "result">("quick");
  const [source, setSource] = useState("");
  const [language, setLanguage] = useState(locale);
  const [sourceOnly, setSourceOnly] = useState(false);
  const [detail, setDetail] = useState<Detail>("standard");
  const [saved, setSaved] = useState<Snapshot>();
  const [draft, setDraft] = useState<Draft>();
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [dirty, setDirty] = useState(false);
  const vi = locale === "vi";
  const input = { prompt: prompt.trim(), source: source.trim(), language, sourceOnly, detail, aspect };
  const same = Boolean(saved?.version && saved.input.prompt === input.prompt && saved.input.source === input.source &&
    saved.input.sourceOnly === sourceOnly && saved.input.language === language &&
    (saved.input.detail ?? "standard") === detail && (!saved.input.aspect || saved.input.aspect === aspect));

  if (owner !== scope) {
    setOwner(scope);
    setStep("quick");
    setSource("");
    setSourceOnly(false);
    setDetail("standard");
    setSaved(undefined);
    setDraft(undefined);
    setDirty(false);
    setError("");
    setBusy("");
  }

  function report(reason: unknown) {
    const status = reason instanceof APIError ? reason.status : 0;
    if (status === 409) setError(vi ? "Bản nháp đã đổi ở tab khác. Tải lại trang để mở bản mới." : "Changed in another tab. Reload to open the latest draft.");
    else if (status === 422 || status === 400) setError(vi ? "Kiểm tra tiêu đề, độ dài, thông tin nhạy cảm và các trích đoạn nguồn." : "Check title, lengths, sensitive data and source excerpts.");
    else setError(vi ? "Chưa thể xử lý bản nháp. Kiểm tra kết nối và thử lại." : "Could not process the draft. Check your connection and retry.");
  }

  async function run(action: "read" | "analyze" | "approve") {
    if (busy) return;
    if (action === "analyze" && same) { reopen(); return; }
    if (action === "analyze" && saved?.version && !window.confirm(vi ? "Thay bản nháp hiện tại bằng phân tích mới?" : "Replace this draft with a new analysis?")) return;
    setBusy(action);
    setError("");
    try {
      const next = await boundedImageRequest(action === "analyze" ? 45000 : 15000, signal => requestJson(path + (action === "read" ? "" : "/" + action),
        action === "read" ? { cache: "no-store", signal } : { method: "POST", signal,
          body: { version: saved?.version ?? 0, ...(action === "analyze" ? { input } : { draft }) } }, readSnapshot));
      if (sessionIdentity.getSnapshot().epoch !== scope) return;
      setSaved(next);
      if (action !== "read") {
        setDraft(next.draft);
        setDirty(false);
        setStep(action === "approve" ? "design" : "review");
        if (action === "approve") setPrompt(next.input.prompt || next.draft.title);
      }
    } catch (reason) { if (sessionIdentity.getSnapshot().epoch === scope) report(reason); }
    finally { if (sessionIdentity.getSnapshot().epoch === scope) setBusy(""); }
  }

  function reopen() {
    if (!saved?.version) return;
    setPrompt(saved.input.prompt);
    setSource(saved.input.source);
    setLanguage(saved.input.language);
    setSourceOnly(saved.input.sourceOnly);
    setDetail(saved.input.detail ?? "standard");
    if (saved.input.aspect) restoreAspect?.(saved.input.aspect);
    setDraft(saved.draft);
    setDirty(false);
    setError("");
    setStep("review");
  }

  function update(next: Draft) {
    setDraft(next);
    setDirty(true);
    setError("");
  }

  const save = useEffectEvent(async () => {
    if (!saved || !draft || busy || sessionIdentity.getSnapshot().epoch !== scope) return;
    setBusy("save");
    try {
      const next = await boundedImageRequest(15000, signal => requestJson(path, { method: "PUT", signal, body: { version: saved.version, draft } }, readSnapshot));
      if (sessionIdentity.getSnapshot().epoch === scope) {
        setSaved(next);
        markSaved(draft);
      }
    } catch (reason) { if (sessionIdentity.getSnapshot().epoch === scope) report(reason); }
    finally { if (sessionIdentity.getSnapshot().epoch === scope) setBusy(""); }
  });
  const markSaved = useEffectEvent((submitted: Draft) => {
    if (submitted === draft) setDirty(false);
  });

  // Serialize saves. A response for an earlier edit only advances the version.
  useEffect(() => {
    if (!dirty || !draft || !saved || busy || error) return;
    const timer = window.setTimeout(() => void save(), 450);
    return () => window.clearTimeout(timer);
  }, [draft, saved, dirty, busy, path, error, vi]);

  return { vi, step, setStep, source, setSource, language, setLanguage, sourceOnly, setSourceOnly, detail, setDetail,
    saved, draft, busy, error, dirty, same, run, update, reopen, retry: () => setError(""),
    start: () => { setStep("describe"); if (!saved) void run("read"); },
    validInput: Boolean(input.source || (input.prompt && !sourceOnly)) };
}

export type Review = ReturnType<typeof useContentReview>;
