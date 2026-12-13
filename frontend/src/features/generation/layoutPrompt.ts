import type { ImageLayout } from "@/features/images/api";

// Persist the instruction in the existing prompt draft and frozen job payload.
// Only interpret a complete final line, leaving ordinary user text intact.
export function splitLayout(prompt: string) {
  const match = /\n\n\[Layout: ([a-z]+(?:-[a-z]+)*)\] [^\r\n]+$/u.exec(prompt);
  if (!match) return { text: prompt, id: "", suffix: "" };
  return { text: prompt.slice(0, match.index), id: match[1], suffix: match[0] };
}

export function layoutSuffix(layout: ImageLayout) {
  return `\n\n[Layout: ${layout.id}] ${layout.instruction}`;
}
