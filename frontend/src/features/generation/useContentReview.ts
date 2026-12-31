import { useEffect, useState, useEffectEvent } from "react";
import { boundedImageRequest } from "@/features/images/request-lifetime";
import type { AspectRatio } from "@/features/images/sizes";
import { sessionIdentity } from "@/features/auth/session-identity";
import { APIError, readJsonObject, requestJson } from "@/lib/api/client";

type Language = "vi" | "en";
type Detail = "brief" | "standard" | "detailed";
type DraftAction = "read" | "analyze" | "import" | "approve";
type Input = { audience?: string; goal?: string; manual?: boolean; prompt: string; source: string; language: Language; sourceOnly: boolean; aspect?: AspectRatio; detail?: Detail };
export type Item = { label: string; description: string; origin: "ai" | "source" | "user"; quote: string; excluded?: boolean };
export type Group = { relationship?: string; priority?: "high" | "medium" | "low"; heading: string; visual: string; kind: string; items: Item[]; excluded?: boolean };
export type Draft = { designIntent?: Record<string,string>; title: string; subtitle: string; hero: string; audience: string; goal: string; sections: Group[]; missing: string[] };
type Snapshot = { quantityWarnings?: { path: string; value: string }[]; version: number; approved: boolean; input: Input; draft: Draft; targetCharacters?: number; suggestedCharacters?: { low?: number; high: number } };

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
  const [step, setStep] = useState<"quick" | "describe" | "review" | "result">("quick");
  const [audience, setAudience] = useState("");
  const [goal, setGoal] = useState("");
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
  const input = { audience: audience.trim(), goal: goal.trim(), prompt: prompt.trim(), source: source.trim(), language, sourceOnly, detail, aspect };
  const sameInput = Boolean(saved?.version && saved.input.prompt === input.prompt && saved.input.source === input.source &&
    (saved.input.audience ?? "") === input.audience && (saved.input.goal ?? "") === input.goal &&
    saved.input.sourceOnly === sourceOnly && saved.input.language === language &&
    (saved.input.detail ?? "standard") === detail && (!saved.input.aspect || saved.input.aspect === aspect));

  const same = sameInput && !saved?.input.manual;
  const sameManual = sameInput && !!saved?.input.manual;

  if (owner !== scope) {
    setOwner(scope);
    setStep("quick");
    setAudience("");
    setGoal("");
    setSource("");
    setSourceOnly(false);
    setDetail("standard");
    setSaved(undefined);
    setDraft(undefined);
    setDirty(false);
    setError("");
    setBusy("");
  }

  function report(reason: unknown, action: DraftAction | "save") {
    const status = reason instanceof APIError ? reason.status : 0;
    const code = reason instanceof APIError ? reason.code : "";
    if (status === 401) setError(vi ? "Phiên đăng nhập đã hết hạn. Hãy đăng nhập lại." : "Your session expired. Sign in again.");
    else if (status === 404) setError(vi ? "Không tìm thấy thiết kế. Hãy mở lại từ dự án." : "Design not found. Reopen it from the project.");
    else if (code === "content_unavailable" && action === "read") setError(vi ? "Kho bản nháp tạm thời không khả dụng. Hãy thử tải lại hoặc chọn Tạo nhanh." : "Draft storage is temporarily unavailable. Retry loading or switch to Quick.");
    else if (code === "content_unavailable") setError(vi ? "Kho bản nháp tạm thời không khả dụng. Thay đổi chưa được lưu." : "Draft storage is temporarily unavailable. Changes have not been saved.");
    else if (action === "read") setError(vi ? "Chưa tải được bản nháp. Hãy thử tải lại." : "Could not load your draft. Please retry.");
    else if (code === "analysis_failed") setError(vi ? "AI chưa tạo được bản nháp. Hãy bổ sung thông tin hoặc thử lại." : "AI could not produce a draft. Add more details or retry.");
    else if (code === "import_too_large") setError(vi ? "Kiểm tra văn bản. Tối đa 10 nhóm, 48 ý và 160 ký tự mỗi nhãn. Bản nháp cũ vẫn được giữ." : "Check your text. Up to 10 groups, 48 items and 160 characters per label. Your previous draft is unchanged.");
    else if (status === 409) setError(vi ? "Bản nháp đã đổi ở tab khác. Tải lại trang để mở bản mới." : "Changed in another tab. Reload to open the latest draft.");
    else if (status === 422 || status === 400) setError(vi ? "Kiểm tra tiêu đề, độ dài, thông tin nhạy cảm và các trích đoạn nguồn." : "Check title, lengths, sensitive data and source excerpts.");
    else setError(vi ? "Chưa thể xử lý bản nháp. Kiểm tra kết nối và thử lại." : "Could not process the draft. Check your connection and retry.");
  }

  async function run(action: DraftAction) {
    if (busy) return;
    const creating = action === "analyze" || action === "import";
    if (creating && (action === "import" ? sameManual : same)) { reopen(); return; }
    if (creating && saved?.version && !window.confirm(vi ? "Thay bản nháp hiện tại bằng nội dung mới?" : "Replace the current draft?")) return;
    setBusy(action);
    setError("");
    try {
      const next = await boundedImageRequest(action === "analyze" ? 45000 : 15000, signal => requestJson(path + (action === "read" ? "" : "/" + action),
        action === "read" ? { cache: "no-store", signal } : { method: "POST", signal,
          body: { version: saved?.version ?? 0, ...(creating ? { input } : { draft }) } }, readSnapshot));
      if (sessionIdentity.getSnapshot().epoch !== scope) return;
      setSaved(next);
      if (action !== "read") {
        setDraft(next.draft);
        setDirty(false);
        if (creating) setStep("review");
        if (action === "approve" && next.approved) return next;
      }
    } catch (reason) { if (sessionIdentity.getSnapshot().epoch === scope) report(reason, action); }
    finally { if (sessionIdentity.getSnapshot().epoch === scope) setBusy(""); }
  }

  function reopen() {
    if (!saved?.version) return;
    setPrompt(saved.input.prompt);
    setAudience(saved.input.audience ?? "");
    setGoal(saved.input.goal ?? "");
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
    } catch (reason) { if (sessionIdentity.getSnapshot().epoch === scope) report(reason, "save"); }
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

  return { vi, audience, setAudience, goal, setGoal, step, setStep, source, setSource, language, setLanguage, sourceOnly, setSourceOnly, detail, setDetail,
    saved, draft, busy, error, dirty, same, sameManual, run, update, reopen, retry: () => setError(""),
    start: () => { setStep("describe"); if (!saved) void run("read"); },
    validInput: Boolean(input.source || (input.prompt && !sourceOnly)) };
}

export type Review = ReturnType<typeof useContentReview>;
