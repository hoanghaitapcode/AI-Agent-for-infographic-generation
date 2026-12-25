import { useEffect, useMemo, useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { useCapability } from "@/features/images/useCapability";
import type { ImageLayout, VisualStyle } from "@/features/images/api";
import { DesignCards } from "../DesignCards";
import { DesignPreview } from "../DesignPreview";
import { LayoutPicker } from "../LayoutPicker";
import { StylePicker } from "../StylePicker";
import type { ImageDraft } from "../layoutPrompt";
import { validDesigns, type DesignReview } from "../designSuggestions";
import { planningApi, type Outline } from "./api";
import { sectionItems } from "./reviewCoverage";

const noStyles: VisualStyle[] = [];

type Props = {accountScope?: string | null; guidedStyles?: VisualStyle[] | null; draft: ImageDraft; select: (draft:ImageDraft) => void; outline: Outline; version: number; locale: "en" | "vi"; disabled: boolean};

function eligibleLayouts(outline: Outline, layouts: ImageLayout[]) {
  const copy = outline.pages.flatMap(page => [page.title, ...page.sections.flatMap(section =>
    [section.heading, section.textLabels?.length ? "" : section.text, ...sectionItems(section).map(item => item.text)])]);
  if (new Set(copy.join(" ").match(/\b(?:1\d{3}|20\d{2})\b/g)).size >= 2) return layouts;
  return layouts.map(item => ({...item, variants:item.variants?.filter(v => v.id !== "timeline")}));
}

export function GuidedDesigns(props: Props) {
  const t = useTranslations("outline");
  const {layouts, styles, status, retry} = useCapability();
  if (status === "loading") return <p role="status">{t("loadingDesigns")}</p>;
  if (!layouts?.length || (props.guidedStyles === undefined && !styles?.length)) return <div role="alert">
    <p>{t("catalogError")}</p>
    <Button variant="outline" onClick={retry}>{t("reloadCatalog")}</Button>
  </div>;
  return <Chooser {...props} catalog={layouts} styles={(props.guidedStyles === undefined ? styles : props.guidedStyles) ?? noStyles} />;
}

function Chooser({accountScope, draft, select, outline, version, locale, disabled, catalog, styles}: Props & {catalog: ImageLayout[]; styles: VisualStyle[]}) {
  const t = useTranslations("outline");
  const layouts = useMemo(() => eligibleLayouts(outline, catalog), [outline, catalog]);
  const [review, setReview] = useState<DesignReview | null>();
  const [attempt, retry] = useState(0);
  useEffect(() => {
    let current = true;
    const body = {contentHash:outline.contentHash, baseWorkspaceVersion:version, locale, catalogVersion:"guided-v1"};
    async function suggest() {
      if (!current) return;
      const result = await planningApi(outline).suggestDesigns(outline.id, body);
      if (!current) return;
      if (result.approvedOutlineId !== outline.id || !Array.isArray(result.recommendations) ||
          !Object.entries(body).every(([key,value]) => result[key] === value)) {
        setReview(null);
        return;
      }
      setReview({source:"server", designs:validDesigns(result.recommendations, layouts, styles)});
    }
    queueMicrotask(() => void suggest().catch(() => { if (current) setReview(null); }));
    return () => { current = false; };
  }, [outline, version, locale, layouts, styles, attempt]);
  return <section className="grid min-w-0 gap-3 rounded-xl border p-4" aria-label={t("chooseDesign")}>
    <h3 className="font-semibold">{t("chooseDesign")}</h3>
    {review?.designs.length ? <>
      <p role="status">{t("matchingDesigns",{count:review.designs.length})}</p>
      <DesignCards review={review} draft={draft} disabled={disabled} onChange={select} />
    </> : review === undefined ? <p role="status">{t("loadingDesigns")}</p> : <>
      <p role="status">{t(review ? "emptyDesigns" : "designError")}</p>
      <Button variant="outline" disabled={disabled} onClick={() => {setReview(undefined); retry(attempt + 1);}}>
        {t("retryDesigns")}
      </Button>
    </>}
    <LayoutPicker layouts={layouts} draft={draft} disabled={disabled} onChange={select} />
    <StylePicker options={styles} layout={draft.layoutId} value={draft.styleId} disabled={disabled}
      onChange={styleId => select({...draft,styleId})} />
    <DesignPreview accountScope={accountScope} layouts={layouts} styles={styles} value={draft} disabled={disabled}
      onChange={choice => select({prompt:"", ...choice})} />
  </section>;
}
