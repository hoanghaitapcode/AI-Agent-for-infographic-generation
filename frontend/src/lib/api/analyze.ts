import { fetchApi } from "./client";

export async function analyzeContent(data: { inputType: string; content: string; url?: string }) {
  return fetchApi("/analyze", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export async function getTemplateSuggestions(industry: string, type: string) {
  return fetchApi(`/suggest/templates?industry=${encodeURIComponent(industry)}&type=${encodeURIComponent(type)}`);
}

export async function renderInfographic(data: any) {
  const response = await fetch("http://localhost:18080/api/v1/render", {
    method: "POST",
    headers: { "Content-Type": "application/json", "Accept": "image/svg+xml" },
    body: JSON.stringify(data),
  });
  if (!response.ok) throw new Error("Render failed");
  return response.text();
}

export interface GenerateImageOptions {
  model?: string;
  size?: string;
  quality?: string;
  background?: string;
  n?: number;
}

export async function generateImage(prompt: string, options: GenerateImageOptions = {}) {
  return fetchApi("/images/generate", {
    method: "POST",
    body: JSON.stringify({
      prompt,
      targetElementId: "demo",
      idempotencyKey: Date.now().toString(),
      model: options.model,
      size: options.size,
      quality: options.quality,
      background: options.background,
      n: options.n || 1,
    }),
  });
}

export async function getJobStatus(jobId: string) {
  return fetchApi(`/jobs/${encodeURIComponent(jobId)}`);
}
