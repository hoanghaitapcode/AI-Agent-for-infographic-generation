import { DesignSample } from "./DesignSample";
import { Check } from "lucide-react";
import { useLocale } from "next-intl";
import type { DesignReview } from "./designSuggestions";
import type { ImageDraft } from "./layoutPrompt";
import { summarizeContent } from "./suggestLayouts";
import styles from "./generation.module.css";

export function DesignCards({ review, draft, disabled, onChange }: {
  review: DesignReview;
  draft: ImageDraft;
  disabled: boolean;
  onChange: (draft: ImageDraft) => void;
}) {
  const locale = useLocale() === "vi" ? "vi" : "en";
  const vi = locale === "vi";
  const summary = review.source === "offline" && summarizeContent(draft.prompt, vi);
  return <div className="mb-4 grid gap-2">
    {summary && <div className="mb-2 border-l-2 border-primary pl-3 text-sm wrap-anywhere">
      <h3 className="text-xs text-muted-foreground">{vi ? "Tóm tắt nội dung" : "Content summary"}</h3>
      <p className="mt-1 font-semibold">{summary.kind}</p>
      <p>{summary.topic}</p>
      <p className="mt-1 text-xs text-muted-foreground">
        {vi ? "Không kết nối được. Gợi ý dựa trên từ khóa." : "Service unavailable. Showing keyword suggestions."}
      </p>
    </div>}
    {review.source === "rules" && <span className="justify-self-start rounded-full bg-secondary px-2 py-1 text-xs text-secondary-foreground">
      {vi ? "Theo quy tắc có sẵn" : "Rule-based suggestions"}
    </span>}
    <p className="text-xs text-muted-foreground">
      {vi ? "Mẫu Thời đại AI minh họa từng cặp bố cục và phong cách."
        : "The AI era samples illustrate each layout and style pair."}
    </p>
    {review.designs.map(({ layout, variant, style, reason }) => {
      const active = draft.layoutId === layout.id && draft.variantId === variant?.id && draft.styleId === style.id;
      return <button key={`${layout.id}:${variant?.id ?? ""}:${style.id}`} type="button" aria-pressed={active}
        className={styles.designCard}
        disabled={disabled}
        onClick={() => onChange({ prompt: draft.prompt, layoutId: layout.id, variantId: variant?.id, styleId: style.id })}>
        <DesignSample layoutId={layout.id} variantId={variant?.id} styleId={style.id} locale={locale}
          ratio="16:9" alt="" eager className="h-auto w-full rounded-md" />
        <span className="grid gap-0.5">
          <span className="flex items-center justify-between gap-1 text-sm font-semibold">
            <span>{layout[locale]}{variant && ` · ${variant[locale]}`}</span>
            {active && <Check size={16} className={`${styles.designAccent} shrink-0`} aria-hidden="true" />}
          </span>
          <span className={`${styles.designAccent} text-xs font-semibold`}>{style[locale]}</span>
          <span className="mt-0.5 text-xs text-muted-foreground">{reason}</span>
        </span>
      </button>;
    })}
  </div>;
}
