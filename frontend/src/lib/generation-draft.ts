import { promptLength, PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import type { PromptDraft } from "@/types/generation";

export function readPromptDraft(value: string | null): PromptDraft | null {
  try {
    const draft: unknown = JSON.parse(value ?? "null");
    if (draft && typeof draft === "object" && "prompt" in draft && typeof draft.prompt === "string" && draft.prompt.trim() && promptLength(draft.prompt) <= PROMPT_MAX_LENGTH) return { prompt: draft.prompt };
  } catch { /* Invalid or outdated storage is ignored. */ }
  return null;
}
