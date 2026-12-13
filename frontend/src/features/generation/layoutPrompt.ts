import type { ImageLayout, ImageVariant } from "@/features/images/api";

// Persist the instruction in the existing prompt draft and frozen job payload.
// Only interpret a complete final line, leaving ordinary user text intact.
export function splitLayout(prompt: string) {
  const match = /\n\n\[Layout: ([a-z]+(?:-[a-z]+)*)\] (?:\[Variant: ([a-z0-9-]+)\] )?[^\r\n]+$/u.exec(prompt);
  if (!match) return { text: prompt, id: "", suffix: "" };
  return { text: prompt.slice(0, match.index), id: match[1], variantId: match[2], suffix: match[0] };
}

export function layoutSuffix(layout: ImageLayout, variant?: ImageVariant) {
  if (variant) return `\n\n[Layout: ${layout.id}] [Variant: ${variant.id}] ${variant.instruction}`;
  return `\n\n[Layout: ${layout.id}] ${layout.instruction}`;
}
