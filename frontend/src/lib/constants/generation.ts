export const PROMPT_MAX_LENGTH = 10_000;

// Match Go rune counts and PostgreSQL char_length, including non-BMP characters.
export const promptLength = (value: string) => Array.from(value).length;
export const limitPrompt = (value: string) => value.length <= PROMPT_MAX_LENGTH
  ? value : Array.from(value).slice(0, PROMPT_MAX_LENGTH).join("");
export const REQUEST_TIMEOUT_MS = 15000;
export const LANDING_DRAFT_KEY = "infocraft:landing-draft:v1";
export const generationDraftKey = (userId: string, projectId: string) => `infocraft:generation-draft:${userId}:${projectId}`;
