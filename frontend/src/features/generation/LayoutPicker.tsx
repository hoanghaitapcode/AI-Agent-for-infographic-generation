import { useEffect, useId, useState } from "react";
import { apiClient } from "@/lib/api/client";
import { Check, Sparkles } from "lucide-react";
import { suggestLayouts, summarizeContent } from "./suggestLayouts";
import { useLocale } from "next-intl";
import type { ImageLayout } from "@/features/images/api";
import { PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import { layoutSuffix, splitLayout } from "./layoutPrompt";
import styles from "./generation.module.css";

type Review = {
  topic: string;
  summary: string;
  kind: string;
  sections: string[] | null;
  recommendations: { layoutId: string; variantId?: string; reason: string }[];
};

export function LayoutPicker({ layouts, prompt, disabled, onChange, projectId }: {
  projectId?: string;
  layouts?: ImageLayout[];
  prompt: string;
  disabled: boolean;
  onChange: (prompt: string) => void;
}) {
  const vi = useLocale() === "vi";
  const fieldId = useId();
  const [request, setRequest] = useState<{
    text: string; projectId: string; vi: boolean; controller: AbortController; result?: Review | null;
  } | null>(null);
  const { text, id, variantId } = splitLayout(prompt);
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
      const response = await apiClient<Review | { fallback: true }>(
        `/api/v1/projects/${encodeURIComponent(projectId)}/images/suggest-layouts`,
        { method: "POST", body: JSON.stringify({ prompt: text, locale: vi ? "vi" : "en" }),
          signal: pending.controller.signal, timeoutMs: 17000 },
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
  const remaining = PROMPT_MAX_LENGTH - text.length;
  const selected = available.find(item => item.id === id);
  const limited = available.some(item => layoutSuffix(item).length > remaining ||
    item.variants?.some(v => layoutSuffix(item, v).length > remaining));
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
          disabled={disabled || layoutSuffix(layout, variant).length > remaining}
          onClick={() => onChange(text + layoutSuffix(layout, variant))}>
          <span className="flex items-center justify-between text-sm font-semibold">
            <span>{vi ? layout.vi : layout.en}{variant && ` · ${vi ? variant.vi : variant.en}`}</span>
            {layout.id === id && variant?.id === variantId && <Check size={16} aria-hidden="true" />}
          </span>
          <span className="text-xs text-muted-foreground">{reason}</span>
        </button>)}
    </div>}
      <select id={fieldId} value={id} disabled={disabled} onChange={event => {
        const layout = available.find(item => item.id === event.target.value);
        onChange(layout ? text + layoutSuffix(layout) : text);
      }}>
        <option value="">{vi ? "Tự do" : "Freeform"}</option>
        {id && !available.some(item => item.id === id) && <option value={id}>{id}</option>}
        {available.map(item => <option key={item.id} value={item.id}
          disabled={layoutSuffix(item).length > remaining}>{vi ? item.vi : item.en}</option>)}
      </select>
    {!!selected?.variants?.length && <div className="mt-3 grid gap-2">
      <label htmlFor={fieldId + "-variant"}>{vi ? "Biến thể bố cục" : "Layout variant"}</label>
      <select id={fieldId + "-variant"} value={variantId ?? ""} disabled={disabled}
        onChange={event => {
          const variant = selected.variants?.find(v => v.id === event.target.value);
          onChange(text + layoutSuffix(selected, variant));
        }}>
        <option value="" disabled={layoutSuffix(selected).length > remaining}>{vi ? "Mặc định" : "Default"}</option>
        {selected.variants.map(v => <option key={v.id} value={v.id}
          disabled={layoutSuffix(selected, v).length > remaining}>{vi ? v.vi : v.en}</option>)}
      </select>
    </div>}
    {limited && <p className={styles.fieldHelp}>{vi
      ? "Rút ngắn mô tả để chọn thêm bố cục trong giới hạn 2.000 ký tự."
      : "Shorten the prompt to fit more layouts within 2,000 characters."}</p>}
  </div>;
}
