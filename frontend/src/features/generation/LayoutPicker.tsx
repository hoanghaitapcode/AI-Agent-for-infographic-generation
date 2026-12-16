import { useEffect, useId, useState } from "react";
import { readJsonObject, requestJson } from "@/lib/api/client";
import { Check, Sparkles } from "lucide-react";
import { suggestLayouts, summarizeContent } from "./suggestLayouts";
import { useLocale } from "next-intl";
import type { ImageLayout } from "@/features/images/api";
import type { ImageDraft } from "./layoutPrompt";
import styles from "./generation.module.css";

type Review = {
  topic: string;
  summary: string;
  kind: string;
  sections: string[] | null;
  recommendations: { layoutId: string; variantId?: string; reason: string }[];
};

function readReview(value: unknown): Review | { fallback: true } {
  const data = readJsonObject(value);
  if (data.fallback === true) return { fallback: true };
  const { topic, summary, kind, sections, recommendations } = data;
  if (typeof topic !== "string" || typeof summary !== "string" || typeof kind !== "string" ||
      (sections != null && (!Array.isArray(sections) || !sections.every(s => typeof s === "string"))) ||
      !Array.isArray(recommendations)) throw new TypeError("Unexpected layout review");
  return { topic, summary, kind, sections: sections ?? null, recommendations: recommendations.map(item => {
    const { layoutId, variantId, reason } = readJsonObject(item);
    if (typeof layoutId !== "string" || (variantId !== undefined && typeof variantId !== "string") ||
        typeof reason !== "string") throw new TypeError("Unexpected layout recommendation");
    return { layoutId, variantId, reason };
  }) };
}

export function LayoutPicker({ layouts, draft, disabled, onChange, projectId }: {
  projectId?: string;
  layouts?: ImageLayout[];
  draft: ImageDraft;
  disabled: boolean;
  onChange: (draft: ImageDraft) => void;
}) {
  const vi = useLocale() === "vi";
  const fieldId = useId();
  const [request, setRequest] = useState<{
    text: string; projectId: string; vi: boolean; controller: AbortController; result?: Review | null;
  } | null>(null);
  const { prompt: text, layoutId: id = "", variantId } = draft;
  if (request && (request.text !== text || request.projectId !== projectId || request.vi !== vi)) setRequest(null);
  const controller = request?.controller;
  useEffect(() => () => controller?.abort(), [controller]);
  const open = request !== null;

  async function toggleSuggestions() {
    if (request || !projectId) {
      setRequest(null);
      return;
    }
    const pending = { text, projectId, vi, controller: new AbortController() };
    setRequest(pending);
    let result: Review | null = null;
    try {
      const response = await requestJson(
        `/api/v1/projects/${encodeURIComponent(projectId)}/images/suggest-layouts`,
        { method: "POST", body: { prompt: text, locale: vi ? "vi" : "en" },
          signal: pending.controller.signal, timeoutMs: 17000 }, readReview,
      );
      if (!("fallback" in response) && response.recommendations.length &&
        response.recommendations.every(rec => layouts?.some(item => item.id === rec.layoutId &&
          (item.variants?.length ? item.variants.some(v => v.id === rec.variantId) : !rec.variantId)))) {
        result = response;
      }
    } catch {
      // Offline, unavailable or timed out. Local rules work without a provider.
    }
    setRequest(current => current === pending ? { ...pending, result } : current);
  }
  if (!layouts?.length && !id) return null;
  const available = layouts ?? [];
  const selected = available.find(item => item.id === id);
  const review = request?.result;
  const suggestions = review ? review.recommendations.flatMap(rec => {
    const layout = available.find(item => item.id === rec.layoutId);
    return layout ? [{ layout, variant: layout.variants?.find(v => v.id === rec.variantId), reason: rec.reason }] : [];
  }) : review === null ? suggestLayouts(text, available, vi).map(rec => ({ ...rec, variant: undefined })) : [];
  const summary = review === null ? summarizeContent(text, vi) : review;
  return <div className={styles.destination}>
    <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
      <label htmlFor={fieldId}>{vi ? "Bố cục infographic" : "Infographic layout"}</label>
      {projectId && available.length > 0 &&
        <button type="button" className="inline-flex items-center gap-1.5 rounded py-1 text-sm font-semibold text-primary disabled:opacity-50"
          disabled={disabled || !text.trim()} aria-expanded={open && Boolean(text.trim())}
          onClick={() => void toggleSuggestions()}>
          <Sparkles size={15} aria-hidden="true" />
          {open && text.trim() ? (vi ? "Ẩn gợi ý" : "Hide suggestions") : (vi ? "Gợi ý bố cục" : "Suggest layouts")}
        </button>}
    </div>
    {open && review === undefined && <p role="status" className={styles.fieldHelp}>
      {vi ? "Đang phân tích nội dung…" : "Analyzing content…"}
    </p>}
    {summary && <div className="mb-3 grid gap-2" aria-live="polite">
      <div className="border-l-2 border-primary pl-3">
        <h3 className="text-xs font-medium text-muted-foreground">{vi ? "Tóm tắt nội dung" : "Content summary"}</h3>
        <p className="mt-1 text-sm font-semibold">{summary.kind}</p>
        <p className="mt-1 text-sm wrap-anywhere">{summary.topic}</p>
        {review ? <>
          <p className="mt-2 text-sm wrap-anywhere">{review.summary}</p>
          {!!review.sections?.length && <ul className="mt-2 list-disc pl-4 text-xs wrap-anywhere">
            {review.sections.map((section, index) => <li key={index}>{section}</li>)}
          </ul>}
        </> : <p className={styles.fieldHelp}>{vi ? "AI chưa khả dụng. Gợi ý dựa trên từ khóa." : "AI unavailable. Showing keyword suggestions."}</p>}
      </div>
      <h3 className="mt-2 text-xs font-medium text-muted-foreground">{vi ? "Bố cục đề xuất" : "Suggested layouts"}</h3>
      {suggestions.map(({ layout, variant, reason }) =>
        <button key={layout.id} type="button" aria-pressed={layout.id === id && variant?.id === variantId}
          className="rounded-lg border border-input p-3 text-left hover:border-primary aria-pressed:border-primary aria-pressed:bg-primary/10 disabled:opacity-50"
          disabled={disabled}
          onClick={() => onChange({ styleId: draft.styleId, prompt: text, layoutId: layout.id, variantId: variant?.id })}>
          <span className="flex items-center justify-between text-sm font-semibold">
            <span>{vi ? layout.vi : layout.en}{variant && ` · ${vi ? variant.vi : variant.en}`}</span>
            {layout.id === id && variant?.id === variantId && <Check size={16} aria-hidden="true" />}
          </span>
          <span className="text-xs text-muted-foreground">{reason}</span>
        </button>)}
    </div>}
      <select id={fieldId} value={id} disabled={disabled} onChange={event => {
        const layout = available.find(item => item.id === event.target.value);
        onChange({ styleId: draft.styleId, prompt: text, layoutId: layout?.id });
      }}>
        <option value="">{vi ? "Tự do" : "Freeform"}</option>
        {id && !available.some(item => item.id === id) && <option value={id}>{id}</option>}
        {available.map(item => <option key={item.id} value={item.id}>{vi ? item.vi : item.en}</option>)}
      </select>
    {!!selected?.variants?.length && <div className="mt-3 grid gap-2">
      <label htmlFor={fieldId + "-variant"}>{vi ? "Biến thể bố cục" : "Layout variant"}</label>
      <select id={fieldId + "-variant"} value={variantId ?? ""} disabled={disabled}
        onChange={event => {
          const variant = selected.variants?.find(v => v.id === event.target.value);
          onChange({ styleId: draft.styleId, prompt: text, layoutId: selected.id, variantId: variant?.id });
        }}>
        <option value="">{vi ? "Mặc định" : "Default"}</option>
        {selected.variants.map(v => <option key={v.id} value={v.id}>{vi ? v.vi : v.en}</option>)}
      </select>
    </div>}

  </div>;
}
