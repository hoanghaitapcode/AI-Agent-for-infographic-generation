import { authenticatedFetch } from "@/features/editor/api/authenticated-fetch";

// Existing document/editor clients retain their contracts; only their URL scope changes.
export function createArtifactFetch(projectId: string, artifactId: string, request: typeof fetch = authenticatedFetch): typeof fetch {
  const prefix = `/api/v1/projects/${encodeURIComponent(projectId)}/`;
  const artifactPrefix = `${prefix}artifacts/${encodeURIComponent(artifactId)}/`;
  const endpoints = ["document", "edit-proposals", "edit-operations", "versions", "restore", "images/generate", "images/enhance-prompt"];
  return (input, init) => {
    const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
    if (!raw.startsWith(prefix)) return request(input, init);
    const suffix = raw.slice(prefix.length);
    if (!endpoints.some(endpoint => suffix === endpoint || suffix.startsWith(`${endpoint}?`) || suffix.startsWith(`${endpoint}/`))) return request(input, init);
    const url = artifactPrefix + suffix;
    return request(input instanceof Request ? new Request(url, input) : url, init);
  };
}
