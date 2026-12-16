import Image from "next/image";
import { Check } from "lucide-react";
import { useLocale } from "next-intl";
import type { DesignReview } from "./designSuggestions";
import type { ImageDraft } from "./layoutPrompt";
import { summarizeContent } from "./suggestLayouts";

export function DesignCards({ review, draft, disabled, onChange }: {
  review: DesignReview;
  draft: ImageDraft;
  disabled: boolean;
  onChange: (draft: ImageDraft) => void;
}) {
  const locale = useLocale() === "vi" ? "vi" : "en";
  const vi = locale === "vi";
  const summary = review.source === "offline" && summarizeContent(draft.prompt, vi);
  const title = vi ? "Thiết kế đề xuất" : "Suggested designs";
  return <section className="mb-4 grid gap-2" aria-label={title}>
    {summary && <div className="mb-2 border-l-2 border-primary pl-3 text-sm wrap-anywhere">
      <h3 className="text-xs text-muted-foreground">{vi ? "Tóm tắt nội dung" : "Content summary"}</h3>
      <p className="mt-1 font-semibold">{summary.kind}</p>
      <p>{summary.topic}</p>
      <p className="mt-1 text-xs text-muted-foreground">
        {vi ? "Không kết nối được. Gợi ý dựa trên từ khóa." : "Service unavailable. Showing keyword suggestions."}
      </p>
    </div>}
    <div className="flex flex-wrap items-center justify-between gap-1">
      <h3 className="text-sm font-semibold">{title}</h3>
      {review.source === "rules" && <span className="rounded-full bg-secondary px-2 py-1 text-xs text-secondary-foreground">
        {vi ? "Theo quy tắc có sẵn" : "Rule-based suggestions"}
      </span>}
    </div>
    <p className="text-xs text-muted-foreground">
      {vi ? "Ảnh mẫu phong cách. Bạn có thể chỉnh từng mục sau khi chọn."
        : "Style samples only. You can adjust each setting after choosing a design."}
    </p>
    {review.designs.map(({ layout, variant, style, reason }) => {
      const active = draft.layoutId === layout.id && draft.variantId === variant?.id && draft.styleId === style.id;
      return <button key={`${layout.id}:${variant?.id ?? ""}:${style.id}`} type="button" aria-pressed={active}
        className="grid grid-cols-[28%_minmax(0,1fr)] items-center gap-3 rounded-xl border border-border bg-card p-2 text-left wrap-anywhere hover:border-primary aria-pressed:border-primary aria-pressed:bg-primary/5 aria-pressed:ring-1 aria-pressed:ring-primary disabled:opacity-60"
        disabled={disabled}
        onClick={() => onChange({ prompt: draft.prompt, layoutId: layout.id, variantId: variant?.id, styleId: style.id })}>
        <Image src={`/styles/${style.id}.svg`} alt="" width={480} height={255} unoptimized className="h-auto w-full rounded-md" />
        <span className="grid gap-0.5">
          <span className="flex items-center justify-between gap-1 text-sm font-semibold">
            <span>{layout[locale]}{variant && ` · ${variant[locale]}`}</span>
            {active && <Check size={16} className="shrink-0 text-primary" aria-hidden="true" />}
          </span>
          <span className="text-xs font-medium text-primary">{style[locale]}</span>
          <span className="mt-0.5 text-xs text-muted-foreground">{reason}</span>
        </span>
      </button>;
    })}
  </section>;
}
