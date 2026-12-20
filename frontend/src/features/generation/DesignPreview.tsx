import { useMemo, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import type { LayoutSelection } from "@/features/images/api";
import { waterSVG } from "./waterSVG";
import css from "./DesignPreview.module.css";

type Preset = { id: string; vi?: string; en?: string };
type Choice = { layoutId: string; variantId?: string; styleId: string };
type Props = {
  layouts: readonly (Preset & { variants?: readonly Preset[] })[];
  styles: readonly Preset[];
  value?: LayoutSelection | null;
  disabled?: boolean;
  ratio?: string;
  onChange: (value: Choice) => void;
};

const ratios = ["1:1", "4:5", "9:16", "16:9"];
const templates = [
  { layoutId: "bento-grid", name: "Bento Grid" },
  { layoutId: "hub-spoke", name: "Hub & Spoke" },
  { layoutId: "linear-progression", name: "Linear Progression (Process)", variantId: "process" },
];
const palettes = [
  { styleId: "craft-handmade", name: "Paper Cut" },
  { styleId: "technical-schematic", name: "Blueprint" },
  { styleId: "chalkboard", name: "Chalkboard" },
];

function Sample({ layout, palette, ratio, alt }: { layout: number; palette: number; ratio: string; alt: string }) {
  const src = useMemo(() => "data:image/svg+xml;charset=utf-8," + encodeURIComponent(waterSVG(layout, palette, ratio)), [layout, palette, ratio]);
  // Isolate SVG filters in individual images, with no network or image optimizer.
  // eslint-disable-next-line @next/next/no-img-element
  return <img alt={alt} src={src} />;
}

export function DesignPreview({ layouts, styles, value, disabled, ratio, onChange }: Props) {
  const t = useTranslations("generation.designPreview");
  const [compare, setCompare] = useState(false);
  const [aspect, setAspect] = useState(ratio && ratios.includes(ratio) ? ratio : "1:1");
  const samples = templates.flatMap(({ layoutId, variantId, name }, layout) => {
    const preset = layouts.find(item => item.id === layoutId);
    if (!preset || (variantId && !preset.variants?.some(item => item.id === variantId))) return [];
    return palettes.flatMap(({ styleId, name: style }, palette) => {
      if (!styles.some(item => item.id === styleId)) return [];
      return [{ layout, palette, name: name + " · " + style, choice: { layoutId, variantId, styleId } }];
    });
  });
  const current = samples.find(({ choice }) => choice.layoutId === value?.layoutId &&
    choice.styleId === value?.styleId && choice.variantId === (value?.variantId || undefined));

  const locale = useLocale() === "vi" ? "vi" : "en";
  const layout = layouts.find(item => item.id === value?.layoutId);
  const style = styles.find(item => item.id === value?.styleId);
  const variant = layout?.variants?.find(item => item.id === value?.variantId);
  const preset = [layout, variant, style].map(item => item?.[locale] || item?.id).filter(Boolean).join(" · ");

  return <section className={css.preview} aria-label={t("title")}>
    <div className={css.tools}>
      <h3>{t("title")}</h3>
      <label>{t("ratio")}
        <select value={aspect} onChange={event => setAspect(event.target.value)}>
          {ratios.map(option => <option key={option}>{option}</option>)}
        </select>
      </label>
      {samples.length > 0 && <button type="button" aria-expanded={compare} onClick={() => setCompare(!compare)}>
        {compare ? t("close") : t("compare", { count: samples.length })}
      </button>}
    </div>
    <p>{t("note")}</p>
    {compare && samples.length ? <div className={css.matrix}>
      {samples.map(sample => <button key={sample.name} type="button" aria-label={sample.name}
        aria-pressed={current === sample} disabled={disabled} onClick={() => onChange(sample.choice)}>
        <Sample {...sample} ratio={aspect} alt={t("topic") + " · " + sample.name} />
        {sample.name}
      </button>)}
    </div> : current ? <figure>
      <Sample {...current} ratio={aspect} alt={t("topic")} />
      <figcaption>{current.name} · {aspect}</figcaption>
    </figure> : <div>{preset && <strong>{preset}</strong>}
      <p>{t(layout && style ? "missing" : "empty")}</p>
    </div>}
  </section>;
}
