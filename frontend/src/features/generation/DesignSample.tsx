import { useMemo } from "react";
import type { LayoutSelection } from "@/features/images/api";
import { aiSampleSvg, type SampleRatio } from "./aiSampleSvg";

export function DesignSample({ layoutId, variantId, styleId, locale, ratio = "4:5", alt, eager, className }: LayoutSelection & {
  locale: "vi" | "en";
  ratio?: SampleRatio;
  alt: string;
  eager?: boolean;
  className?: string;
}) {
  const source = useMemo(() => {
    if (!layoutId || !styleId) return null;
    const svg = aiSampleSvg(layoutId, styleId, variantId, locale, ratio);
    return svg ? "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg) : null;
  }, [layoutId, styleId, variantId, locale, ratio]);

  // SVG illustrations are local and already sized by the sample's viewBox.
  // eslint-disable-next-line @next/next/no-img-element
  return source ? <img src={source} alt={alt} decoding="async" loading={eager ? "eager" : "lazy"} className={className} /> : null;
}
