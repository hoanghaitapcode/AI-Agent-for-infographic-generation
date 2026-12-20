import { UUID_PATTERN } from "@/features/artifacts/types";
import type { ImageLayout, ImageVariant, VisualStyle } from "@/features/images/api";
import { APIError, readJsonObject, requestJson } from "@/lib/api/client";
import { suggestLayouts } from "./suggestLayouts";

export type Design = {
  layout: ImageLayout;
  variant?: ImageVariant;
  style: VisualStyle;
  reason: string;
};

export type DesignReview = {
  analysisId?: string;
  designs: Design[];
  source: "server" | "rules" | "offline";
};

export function readDesignReview(value: unknown, layouts: ImageLayout[], styles: VisualStyle[]): DesignReview {
  const { analysisId, recommendations, fallback } = readJsonObject(value);
  if (fallback !== undefined && typeof fallback !== "boolean") throw new TypeError("Invalid recommendation source");
  if (analysisId != null && analysisId !== "" && (typeof analysisId !== "string" || !UUID_PATTERN.test(analysisId))) {
    throw new TypeError("Invalid analysis ID");
  }
  if (!Array.isArray(recommendations) || recommendations.length !== 3) {
    throw new TypeError("Expected three design recommendations");
  }

  const designs = validDesigns(recommendations, layouts, styles);
  if (designs.length !== 3) throw new TypeError("Invalid or duplicate design recommendation");
  return { analysisId: analysisId || undefined, designs, source: fallback ? "rules" : "server" };
}

export function validDesigns(recommendations: unknown[], layouts: ImageLayout[], styles: VisualStyle[]): Design[] {
  const seen = new Set<string>();
  const designs: Design[] = [];
  for (const item of recommendations) {
    if (!item || typeof item !== "object" || Array.isArray(item)) continue;
    const { layoutId, variantId, styleId, reason } = readJsonObject(item);
    const layout = layouts.find(option => option.id === layoutId);
    const variant = layout?.variants?.find(option => option.id === variantId);
    const style = styles.find(option => option.id === styleId);
    if (!layout || (variantId != null && !variant) || !style || !/^[a-z0-9-]+$/.test(style.id) ||
        typeof reason !== "string" || !reason.trim()) {
      continue;
    }
    const key = JSON.stringify([layout.id, variant?.id, style.id]);
    if (seen.has(key)) continue;
    seen.add(key);
    designs.push({ layout, variant, style, reason: reason.trim() });
    if (designs.length === 3) break;
  }
  return designs;
}

export async function suggestDesigns(
  projectId: string, prompt: string, locale: "vi" | "en",
  layouts: ImageLayout[], styles: VisualStyle[], signal: AbortSignal,
): Promise<DesignReview> {
  try {
    return await requestJson(
      `/api/v1/projects/${encodeURIComponent(projectId)}/images/suggest-designs`,
      { method: "POST", body: { prompt, locale }, signal, timeoutMs: 30_000 },
      value => readDesignReview(value, layouts, styles),
    );
  } catch (error) {
    signal.throwIfAborted();
    if (!(error instanceof APIError) || !styles.length) throw error;
    if (error.status > 0 && error.status < 500 && error.status !== 404) throw error;
    const designs = suggestLayouts(prompt, layouts, locale === "vi").map(({ layout, reason }, index) => ({
      layout, reason,
      style: styles.find(item => item.recommendedLayout === layout.id) ?? styles[index % styles.length],
    }));
    if (!designs.length) throw error;
    return { designs, source: "offline" };
  }
}
