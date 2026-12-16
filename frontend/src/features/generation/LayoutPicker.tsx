import { useId } from "react";
import { Sparkles } from "lucide-react";
import { useLocale } from "next-intl";
import type { ImageLayout } from "@/features/images/api";
import type { ImageDraft } from "./layoutPrompt";
import type { useDesignSuggestions } from "./useDesignSuggestions";
import { DesignCards } from "./DesignCards";
import styles from "./generation.module.css";

export function LayoutPicker({ layouts, draft, disabled, onChange, suggestions }: {
  suggestions?: ReturnType<typeof useDesignSuggestions>;
  layouts?: ImageLayout[];
  draft: ImageDraft;
  disabled: boolean;
  onChange: (draft: ImageDraft) => void;
}) {
  const vi = useLocale() === "vi";
  const fieldId = useId();
  const { prompt: text, layoutId: id = "", variantId } = draft;
  if (!layouts?.length && !id) return null;
  const available = layouts ?? [];
  const selected = available.find(item => item.id === id);
  const label = <label htmlFor={fieldId}>{vi ? "Bố cục infographic" : "Infographic layout"}</label>;
  const headingId = fieldId + "-heading";
  return <div className={styles.destination}>
    <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2">
      {suggestions?.open
        ? <h3 id={headingId} className="text-sm font-semibold">{vi ? "Thiết kế đề xuất" : "Suggested designs"}</h3>
        : label}
      {suggestions?.available &&
        <button type="button" className={`${styles.designAccent} inline-flex min-h-10 items-center gap-1.5 rounded text-sm font-semibold disabled:opacity-50`}
          disabled={disabled || !text.trim()} aria-expanded={suggestions.open}
          aria-controls={fieldId + "-designs"} onClick={() => void suggestions.toggle()}>
          <Sparkles size={15} aria-hidden="true" />
          {suggestions.open ? (vi ? "Ẩn gợi ý" : "Hide suggestions") : (vi ? "Gợi ý thiết kế" : "Suggest designs")}
        </button>}
    </div>
    {suggestions?.available && <section id={fieldId + "-designs"} aria-live="polite"
      hidden={!suggestions.open} aria-labelledby={suggestions.open ? headingId : undefined}>
      {suggestions.pending && <p className="mb-3 text-sm text-muted-foreground" role="status">
        {vi ? "Đang phân tích nội dung…" : "Analyzing content…"}
      </p>}
      {suggestions.open && suggestions.review === null && <p className="mb-3 text-sm text-destructive" role="alert">
        {vi ? "Chưa lấy được gợi ý. Bạn có thể tự chọn bố cục và phong cách."
          : "Suggestions are unavailable. You can still choose a layout and style."}
      </p>}
      {suggestions.open && suggestions.review &&
        <DesignCards review={suggestions.review} draft={draft} disabled={disabled} onChange={onChange} />}
    </section>}
    {suggestions?.open && label}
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
