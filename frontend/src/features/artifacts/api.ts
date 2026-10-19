import { APIError } from "@/lib/api/client";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import type { ArtifactListResponse, ArtifactResponse, CreateArtifactResponse, UpdateArtifactInput } from "./types";

// Artifact cookies and endpoints are always scoped to this origin.
async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const timeout = AbortSignal.timeout(REQUEST_TIMEOUT_MS);
  const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
  const response = await fetch(path, {
    ...options,
    signal,
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json", ...options.headers },
  });
  if (!response.ok) {
    let message = response.statusText;
    let code = "unknown_error";
    try {
      const body = await response.json();
      message = body.error?.message ?? body.message ?? message;
      code = body.error?.code ?? code;
    } catch { /* Preserve the HTTP status for non-JSON errors. */ }
    throw new APIError(response.status, code, message);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

const collection = (projectId: string) => `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts`;
const item = (projectId: string, artifactId: string) => `${collection(projectId)}/${encodeURIComponent(artifactId)}`;

export function listArtifacts(projectId: string, signal?: AbortSignal) {
  return request<ArtifactListResponse>(collection(projectId), { signal });
}

export function createArtifact(projectId: string, name: string, signal?: AbortSignal) {
  return request<CreateArtifactResponse>(collection(projectId), { method: "POST", body: JSON.stringify({ name }), signal });
}

export function updateArtifact(projectId: string, artifactId: string, input: UpdateArtifactInput, signal?: AbortSignal) {
  return request<ArtifactResponse>(item(projectId, artifactId), { method: "PATCH", body: JSON.stringify(input), signal });
}

export function deleteArtifact(projectId: string, artifactId: string, signal?: AbortSignal) {
  return request<void>(item(projectId, artifactId), { method: "DELETE", signal });
}
