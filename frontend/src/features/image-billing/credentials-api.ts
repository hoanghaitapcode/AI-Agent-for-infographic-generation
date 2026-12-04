import { APIError, apiClient } from "@/lib/api/client";
import { imageCredentialID, isImageProvider } from "./payload";
import type { ImageCredential, NewImageCredential } from "./model";

const endpoint = "/api/v1/me/image-credentials";

function fields(value: unknown): Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error("Unexpected image credentials response");
  }
  return value as Record<string, unknown>;
}

function parseCredential(value: unknown): ImageCredential {
  const { id, label, provider, status } = fields(value);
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
    const body = fields(await apiClient<unknown>(endpoint, { signal, cache: "no-store" }));
    if (!Array.isArray(body.credentials)) throw new Error("Unexpected image credentials response");
    return { status: "ready", credentials: body.credentials.map(parseCredential) };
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
    const result = fields(await apiClient<unknown>(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ provider: input.provider, label: input.label, apiKey: input.apiKey }),
      signal,
    }));
    return parseCredential(result.credential);
  } catch {
    throw new Error("Could not add image credential");
  }
}

export async function revokeImageCredential(id: string, signal: AbortSignal): Promise<void> {
  if (!imageCredentialID(id)) throw new Error("Invalid image credential reference");
  try {
    await apiClient(`${endpoint}/${encodeURIComponent(id)}`, { method: "DELETE", signal });
  } catch {
    throw new Error("Could not revoke image credential");
  }
}
