import { useId, useRef, useState } from "react";
import { useLocale, useTranslations } from "next-intl";
import type { LayoutSelection } from "@/features/images/api";
import { sampleRatios, type SampleRatio } from "./aiSampleSvg";
import { DesignSample } from "./DesignSample";
import { PreviousDesigns } from "./PreviousDesigns";
import css from "./DesignPreview.module.css";

type Preset = { id: string; vi?: string; en?: string };
export type DesignChoice = { layoutId: string; variantId?: string; styleId: string };
export type PreviewCatalog = {
  layouts: readonly (Preset & { variants?: readonly Preset[] })[];
  styles: readonly Preset[];
};
type Props = PreviewCatalog & {
  value?: LayoutSelection | null;
  disabled?: boolean;
  ratio?: string;
  accountScope?: string | null;
  onChange: (value: DesignChoice) => void;
};

export function DesignPreview({ layouts, styles, value, disabled, ratio, accountScope, onChange }: Props) {
  const t = useTranslations("generation.designPreview");
  const [tab, setTab] = useState<"samples" | "previous">("samples");
  const [compare, setCompare] = useState(false);
  const [browsePreset, setBrowsePreset] = useState("");
  const [aspect, setAspect] = useState<SampleRatio>(sampleRatios.find(item => item === ratio) ?? "4:5");
  const id = useId();
  const sampleTab = useRef<HTMLButtonElement>(null);
  const previousTab = useRef<HTMLButtonElement>(null);
  const locale = useLocale() === "vi" ? "vi" : "en";
  const label = (item: Preset) => item[locale] || item.id;
  const layout = layouts.find(item => item.id === value?.layoutId);
  const style = styles.find(item => item.id === value?.styleId);
  const variant = layout?.variants?.find(item => item.id === value?.variantId);
  const selected = layout && style ? { layoutId: layout.id, variantId: variant?.id, styleId: style.id } : null;
  const layoutPresets = layouts.flatMap(item => [
    { layoutId: item.id, id: item.id, name: label(item), variantId: undefined },
    ...item.variants?.map(option => ({
      layoutId: item.id, id: item.id + ":" + option.id, name: label(item) + " · " + label(option), variantId: option.id,
    })) ?? [],
  ]);
  const activeBrowse = layoutPresets.find(item => item.id === browsePreset)
    ?? layoutPresets.find(item => item.layoutId === layout?.id && item.variantId === variant?.id) ?? layoutPresets[0];
  const description = [layout, variant, style].flatMap(item => item ? [label(item)] : []).join(" · ");
  const visibleTab = accountScope ? tab : "samples";

  function choose(choice: DesignChoice) {
    onChange(choice);
    setCompare(false);
    setBrowsePreset("");
    if (visibleTab === "previous") {
      setTab("samples");
      sampleTab.current?.focus();
    }
  }

  return <section className={css.preview} aria-label={t("title")}>
    <h3 className={css.heading}>{t("title")}</h3>
    {selected && <figure>
      <DesignSample {...selected} locale={locale} ratio={aspect} eager alt={t("topic") + " · " + description} />
      <figcaption>{description} · {aspect}</figcaption>
    </figure>}
    {accountScope && <div className={css.tabs} role="tablist" aria-label={t("title")}
      onKeyDown={event => {
        if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
        event.preventDefault();
        const next = event.key === "Home" ? "samples" : event.key === "End" ? "previous"
          : visibleTab === "samples" ? "previous" : "samples";
        setTab(next);
        (next === "samples" ? sampleTab : previousTab).current?.focus();
      }}>
      <button id={id + "-samples"} ref={sampleTab} type="button" role="tab" aria-selected={visibleTab === "samples"}
        tabIndex={visibleTab === "samples" ? 0 : -1} aria-controls={id + "-sample-panel"} onClick={() => setTab("samples")}>{t("samplesTab")}</button>
      <button id={id + "-previous"} ref={previousTab} type="button" role="tab" aria-selected={visibleTab === "previous"}
        tabIndex={visibleTab === "previous" ? 0 : -1} aria-controls={id + "-previous-panel"} onClick={() => setTab("previous")}>{t("previousTab")}</button>
    </div>}
    <div id={id + "-sample-panel"} role={accountScope ? "tabpanel" : undefined}
      aria-labelledby={accountScope ? id + "-samples" : undefined} hidden={visibleTab !== "samples"} className={css.samplePanel}>
      {visibleTab === "samples" && <>
        <div className={css.tools}>
          <label>{t("ratio")}
            <select value={aspect} onChange={event => setAspect(sampleRatios.find(item => item === event.target.value) ?? "4:5")}>
              {sampleRatios.map(option => <option key={option}>{option}</option>)}
            </select>
          </label>
          {activeBrowse && styles.length > 0 && <button type="button" aria-expanded={compare}
            onClick={() => setCompare(!compare)}>{compare ? t("close") : t("browse")}</button>}
        </div>
        <p>{t("note")}</p>
        {compare && activeBrowse ? <>
          <label className={css.browse}>{t("layoutFilter")}
            <select value={activeBrowse.id} onChange={event => setBrowsePreset(event.target.value)}>
              {layoutPresets.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
            </select>
          </label>
          <div className={css.matrix}>
            {styles.map(item => {
              const choice = { layoutId: activeBrowse.layoutId, variantId: activeBrowse.variantId, styleId: item.id };
              const name = activeBrowse.name + " · " + label(item);
              return <button key={item.id} type="button"
                aria-pressed={selected?.layoutId === choice.layoutId && selected?.variantId === choice.variantId && selected?.styleId === choice.styleId}
                disabled={disabled} onClick={() => choose(choice)}>
                <DesignSample {...choice} locale={locale} ratio={aspect} alt="" />
                {name}
              </button>;
            })}
          </div>
        </> : !selected && <p>{t("empty")}</p>}
      </>}
    </div>
    {accountScope && <div id={id + "-previous-panel"} role="tabpanel" aria-labelledby={id + "-previous"} hidden={visibleTab !== "previous"}>
      {visibleTab === "previous" && <PreviousDesigns key={accountScope} {...{ layouts, styles, locale, disabled }} onSelect={choose} />}
    </div>}
  </section>;
}
