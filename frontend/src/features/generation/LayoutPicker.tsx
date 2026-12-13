import { useId, useState } from "react";
import { Check, Sparkles } from "lucide-react";
import { suggestLayouts, summarizeContent } from "./suggestLayouts";
import { useLocale } from "next-intl";
import type { ImageLayout } from "@/features/images/api";
import { PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import { layoutSuffix, splitLayout } from "./layoutPrompt";
import styles from "./generation.module.css";

export function LayoutPicker({ layouts, prompt, disabled, onChange, allowSuggestions = false }: {
  allowSuggestions?: boolean;
  layouts?: ImageLayout[];
  prompt: string;
  disabled: boolean;
  onChange: (prompt: string) => void;
}) {
  const vi = useLocale() === "vi";
  const fieldId = useId();
  const [reviewedText, setReviewedText] = useState<string | null>(null);
  const { text, id } = splitLayout(prompt);
  if (reviewedText !== null && reviewedText !== text) setReviewedText(null);
  const open = reviewedText === text;
  if (!layouts?.length && !id) return null;
  const available = layouts ?? [];
  const remaining = PROMPT_MAX_LENGTH - text.length;
  const limited = available.some(item => layoutSuffix(item).length > remaining);
  const suggestions = open ? suggestLayouts(text, available, vi) : [];
  const summary = open ? summarizeContent(text, vi) : null;
  return <div className={styles.destination}>
    <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
      <label htmlFor={fieldId}>{vi ? "Bố cục infographic" : "Infographic layout"}</label>
      {allowSuggestions && available.length > 0 &&
        <button type="button" className="inline-flex items-center gap-1.5 rounded py-1 text-sm font-semibold text-primary disabled:opacity-50"
          disabled={disabled || !text.trim()} aria-expanded={open && Boolean(text.trim())}
          onClick={() => setReviewedText(open ? null : text)}>
          <Sparkles size={15} aria-hidden="true" />
          {open && text.trim() ? (vi ? "Ẩn gợi ý" : "Hide suggestions") : (vi ? "Gợi ý bố cục" : "Suggest layouts")}
        </button>}
    </div>
    {summary && <div className="mb-3 grid gap-2" aria-live="polite">
      <div className="border-l-2 border-primary pl-3">
        <h3 className="text-xs font-medium text-muted-foreground">{vi ? "Tóm tắt nội dung" : "Content summary"}</h3>
        <p className="mt-1 text-sm font-semibold">{summary.kind}</p>
        <p className="mt-1 text-sm wrap-anywhere">{summary.topic}</p>
      </div>
      <h3 className="mt-2 text-xs font-medium text-muted-foreground">{vi ? "Bố cục đề xuất" : "Suggested layouts"}</h3>
      {suggestions.map(({ layout, reason }) =>
        <button key={layout.id} type="button" aria-pressed={layout.id === id}
          className="rounded-lg border border-input p-3 text-left hover:border-primary aria-pressed:border-primary aria-pressed:bg-primary/10 disabled:opacity-50"
          disabled={disabled || layoutSuffix(layout).length > remaining}
          onClick={() => onChange(text + layoutSuffix(layout))}>
          <span className="flex items-center justify-between text-sm font-semibold">
            {vi ? layout.vi : layout.en}
            {layout.id === id && <Check size={16} aria-hidden="true" />}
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
    {limited && <p className={styles.fieldHelp}>{vi
      ? "Rút ngắn mô tả để chọn thêm bố cục trong giới hạn 2.000 ký tự."
      : "Shorten the prompt to fit more layouts within 2,000 characters."}</p>}
  </div>;
}
