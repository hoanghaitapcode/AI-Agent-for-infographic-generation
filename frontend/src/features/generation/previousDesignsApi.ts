import { UUID_PATTERN } from "@/features/artifacts/types";
import { readJsonObject, requestJson } from "@/lib/api/client";

export type PreviousDesign = {
  id: string;
  assetUrl: string;
  projectName: string;
  layoutId: string;
  variantId: string;
  styleId: string;
};

export function listPreviousDesigns(before: string | null, signal: AbortSignal) {
  const query = before ? "?" + new URLSearchParams({ before }).toString() : "";
  return requestJson("/api/v1/images/previous-designs" + query, { signal, timeoutMs: 15000, cache: "no-store" }, value => {
    const { items, nextBefore } = readJsonObject(value);
    if (!Array.isArray(items) || (nextBefore !== null && typeof nextBefore !== "string")) {
      throw new TypeError("Unexpected previous design collection.");
    }
    return {
      items: items.map(value => {
        const { id, assetUrl, projectName, layoutId, variantId, styleId } = readJsonObject(value);
        const assetBase = "/api/v1/assets/";
        if (typeof id !== "string" || !UUID_PATTERN.test(id) ||
            typeof assetUrl !== "string" || !assetUrl.startsWith(assetBase) || !UUID_PATTERN.test(assetUrl.slice(assetBase.length)) ||
            typeof projectName !== "string" || typeof layoutId !== "string" ||
            typeof variantId !== "string" || typeof styleId !== "string") {
          throw new TypeError("Unexpected previous design.");
        }
        return { id, assetUrl, projectName, layoutId, variantId, styleId } satisfies PreviousDesign;
      }),
      nextBefore,
    };
  });
}
