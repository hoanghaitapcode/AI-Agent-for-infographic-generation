import { APIError, readJsonObject, requestJson } from "@/lib/api/client";
import { imageCredentialID, isImageProvider } from "./payload";
import type { ImageCredential, NewImageCredential } from "./model";

const endpoint = "/api/v1/me/image-credentials";

function parseCredential(value: unknown): ImageCredential {
  const { id, label, provider, status } = readJsonObject(value);
  if (!imageCredentialID(id) || typeof label !== "string" || !label.trim() ||
      !isImageProvider(provider) || (status !== "active" && status !== "revoked")) {
    throw new Error("Unexpected image credential response");
  }
  return { id, label, provider, status };
}

export type CredentialList =
  | { status: "ready"; credentials: ImageCredential[] }
  | { status: "unsupported" };

export async function listImageCredentials(signal: AbortSignal): Promise<CredentialList> {
  try {
    return await requestJson(endpoint, { signal }, value => {
      const { credentials } = readJsonObject(value);
      if (!Array.isArray(credentials)) throw new Error("Unexpected image credentials response");
      return { status: "ready" as const, credentials: credentials.map(parseCredential) };
    });
  } catch (error) {
    if (error instanceof APIError && [404, 405, 501].includes(error.status)) {
      return { status: "unsupported" };
    }
    // Transport errors can include upstream text. Do not propagate it to UI.
    throw new Error("Could not read image credentials");
  }
}

export async function addImageCredential(input: NewImageCredential, signal: AbortSignal): Promise<ImageCredential> {
  try {
    return await requestJson(endpoint, {
      method: "POST",
      body: { provider: input.provider, label: input.label, apiKey: input.apiKey },
      signal,
    }, value => parseCredential(readJsonObject(value).credential));
  } catch {
    throw new Error("Could not add image credential");
  }
}

export async function revokeImageCredential(id: string, signal: AbortSignal): Promise<void> {
  if (!imageCredentialID(id)) throw new Error("Invalid image credential reference");
  try {
    await requestJson(`${endpoint}/${encodeURIComponent(id)}`, { method: "DELETE", signal }, () => undefined);
  } catch {
    throw new Error("Could not revoke image credential");
  }
}
