import type { LayoutSelection } from "@/features/images/api";

export type ImageDraft = LayoutSelection & { prompt: string };

export function selectionOf(value: LayoutSelection): LayoutSelection {
  return { layoutId: value.layoutId, variantId: value.variantId };
}

// Existing drafts used a final inline instruction. Only decode on hydration,
// never while the user types or when replaying a frozen request.
export function readImageDraft(value: ImageDraft): ImageDraft {
  const { prompt, layoutId, variantId } = value;
  if (layoutId) return { prompt, layoutId, variantId };
  const match = /\n\n\[Layout: ([a-z]+(?:-[a-z]+)*)\] (?:\[Variant: ([a-z0-9-]+)\] )?[^\r\n]+$/u.exec(prompt);
  return match
    ? { prompt: prompt.slice(0, match.index), layoutId: match[1], variantId: match[2] }
    : { prompt };
}
