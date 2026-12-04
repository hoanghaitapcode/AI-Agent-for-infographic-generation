import type { SessionIdentity } from "@/features/auth/session-identity";
import { imageProviders, type ImageBilling, type ImageProvider } from "./model";

export function isImageProvider(value: unknown): value is ImageProvider {
  return imageProviders.some(provider => provider === value);
}

export function imageCredentialID(value: unknown): value is string {
  return typeof value === "string" && /^[a-zA-Z0-9_-]{1,128}$/.test(value);
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** Read only the billing binding, never echo additional fields from storage/transport. */
export function parseImageBilling(value: unknown): ImageBilling | null {
  if (!isObject(value)) return null;
  if (value.source === "platform") return { source: "platform" };
  if (value.source !== "user" || !isImageProvider(value.provider) || !imageCredentialID(value.credentialId)) return null;
  return { source: "user", provider: value.provider, credentialId: value.credentialId };
}

export function immutableImageBilling(value: ImageBilling | undefined): Readonly<ImageBilling> | undefined {
  if (!value) return undefined;
  return Object.freeze(value.source === "platform"
    ? { source: "platform" as const }
    : { source: "user" as const, provider: value.provider, credentialId: value.credentialId });
}

export function imageBillingSessionScope(identity: SessionIdentity): string | null {
  return identity.userId ? `${identity.epoch}:${identity.userId}` : null;
}
