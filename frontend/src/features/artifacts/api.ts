import { readJsonObject, requestJson } from "@/lib/api/client";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { readDocument } from "@/features/editor/api/documents";
import type { Artifact, ArtifactListResponse, ArtifactResponse, CreateArtifactResponse, UpdateArtifactInput } from "./types";

function readArtifact(value: unknown, id?: string): Artifact {
  const artifact = readJsonObject(value);
  if (typeof artifact.id !== "string" || !artifact.id || (id !== undefined && artifact.id !== id) ||
      (artifact.prompt !== undefined && typeof artifact.prompt !== "string")) {
    throw new TypeError("Unexpected artifact response.");
  }
  return artifact as unknown as Artifact;
}

const collection = (projectId: string) => `/api/v1/projects/${encodeURIComponent(projectId)}/artifacts`;
const item = (projectId: string, artifactId: string) => `${collection(projectId)}/${encodeURIComponent(artifactId)}`;

export function listArtifacts(projectId: string, signal?: AbortSignal): Promise<ArtifactListResponse> {
  return requestJson(collection(projectId), { signal, timeoutMs: REQUEST_TIMEOUT_MS }, value => {
    const { items } = readJsonObject(value);
    if (!Array.isArray(items)) throw new TypeError("Expected an artifact collection.");
    return { items: items.map(value => {
      const artifact = readArtifact(value);
      if (typeof artifact.name !== "string" || artifact.projectId !== projectId || !Number.isInteger(artifact.revision)) {
        throw new TypeError("Unexpected artifact metadata.");
      }
      return artifact;
    }) };
  });
}

export function createArtifact(projectId: string, name: string, signal?: AbortSignal): Promise<CreateArtifactResponse> {
  return requestJson(collection(projectId), { method: "POST", body: { name }, signal, timeoutMs: REQUEST_TIMEOUT_MS }, value => {
    const { artifact, document } = readJsonObject(value);
    return { artifact: readArtifact(artifact), document: readDocument(document) };
  });
}

export function getArtifact(projectId: string, artifactId: string, signal?: AbortSignal): Promise<ArtifactResponse> {
  return requestJson(item(projectId, artifactId), { signal, timeoutMs: REQUEST_TIMEOUT_MS },
    value => ({ artifact: readArtifact(readJsonObject(value).artifact, artifactId) }));
}

export function updateArtifact(projectId: string, artifactId: string, input: UpdateArtifactInput, signal?: AbortSignal): Promise<ArtifactResponse> {
  return requestJson(item(projectId, artifactId), { method: "PATCH", body: input, signal, timeoutMs: REQUEST_TIMEOUT_MS },
    value => ({ artifact: readArtifact(readJsonObject(value).artifact, artifactId) }));
}

export function deleteArtifact(projectId: string, artifactId: string, signal?: AbortSignal): Promise<void> {
  return requestJson(item(projectId, artifactId), { method: "DELETE", signal, timeoutMs: REQUEST_TIMEOUT_MS }, () => undefined);
}
