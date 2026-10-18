export const PROMPT_MAX_LENGTH = 2000;
export const REQUEST_TIMEOUT_MS = 15000;
export const LANDING_DRAFT_KEY = "infocraft:landing-draft:v1";
export const generationDraftKey = (userId: string, projectId: string) => `infocraft:generation-draft:${userId}:${projectId}`;
