import type { GenerateJobRequest } from "@/features/images/api";

export type PromptDraft = { prompt: string };

export type GenerationAttempt = GenerateJobRequest & {
  projectId: string;
  jobId?: string;
  providerJobId?: string;
};
