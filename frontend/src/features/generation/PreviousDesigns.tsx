import { useEffect, useState } from "react";
import { useTranslations } from "next-intl";
import type { DesignChoice, PreviewCatalog } from "./DesignPreview";
import { listPreviousDesigns, type PreviousDesign } from "./previousDesignsApi";
import css from "./DesignPreview.module.css";

export function PreviousDesigns({ layouts, styles, locale, disabled, onSelect }: PreviewCatalog & {
  locale: "vi" | "en";
  disabled?: boolean;
  onSelect: (choice: DesignChoice) => void;
}) {
  const t = useTranslations("generation.designPreview");
  const [items, setItems] = useState<PreviousDesign[]>([]);
  const [nextBefore, setNextBefore] = useState<string | null>(null);
  const [pending, setPending] = useState(true);
  const [failed, setFailed] = useState(false);
  const [request, setRequest] = useState({ before: null as string | null });

  useEffect(() => {
    const controller = new AbortController();
    async function read() {
      if (controller.signal.aborted) return;
      try {
        const page = await listPreviousDesigns(request.before, controller.signal);
        if (controller.signal.aborted) return;
        setItems(current => request.before
          ? [...new Map([...current, ...page.items].map(item => [item.id, item])).values()]
          : page.items);
        setNextBefore(page.nextBefore);
      } catch {
        if (!controller.signal.aborted) setFailed(true);
      } finally {
        if (!controller.signal.aborted) setPending(false);
      }
    }
    queueMicrotask(() => void read());
    return () => controller.abort();
  }, [request]);

  function load(before: string | null) {
    setFailed(false);
    setPending(true);
    setRequest({ before });
  }

  return <div className={css.previous} aria-busy={pending}>
    {items.length > 0 && <div className={css.matrix}>
      {items.map(item => {
        const layout = layouts.find(option => option.id === item.layoutId);
        const variant = layout?.variants?.find(option => option.id === item.variantId);
        const style = styles.find(option => option.id === item.styleId);
        const label = [layout?.[locale] || item.layoutId || t("unrecordedLayout"),
          variant?.[locale] || item.variantId, style?.[locale] || item.styleId || t("unrecordedStyle")].filter(Boolean).join(" · ");
        const reusable = layout && style && (!item.variantId || variant);
        return <button type="button" key={item.id} aria-label={label + " · " + item.projectName} disabled={disabled || !reusable}
          onClick={() => { if (reusable) onSelect({ layoutId: layout.id, variantId: variant?.id, styleId: style.id }); }}>
          {/* Authenticated asset URLs are served directly to the browser. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={item.assetUrl} alt="" loading="lazy" decoding="async" />
          <strong>{label}</strong>
          <span>{item.projectName}</span>
        </button>;
      })}
    </div>}
    {pending && <p role="status">{t("loadingPrevious")}</p>}
    {!pending && !failed && items.length === 0 && <p>{t("emptyPrevious")}</p>}
    {failed && <div className={css.tools}><p role="alert">{t("failedPrevious")}</p>
      <button type="button" onClick={() => load(request.before)}>{t("retryPrevious")}</button>
    </div>}
    {!pending && !failed && nextBefore && <button type="button" className={css.more} onClick={() => load(nextBefore)}>{t("morePrevious")}</button>}
  </div>;
}
