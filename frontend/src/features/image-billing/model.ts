export const imageProviders = ["openai", "gpti2", "gemini"] as const;
export type ImageProvider = (typeof imageProviders)[number];
export type ImageBillingSource = "platform" | ImageProvider;

export type ImageBilling =
  | { source: "platform" }
  | { source: "user"; provider: ImageProvider; credentialId: string };

export type ImageBillingSelection =
  | { source: "platform" }
  | { source: "user"; provider: ImageProvider; credentialId: string | null };

// Only public owner-scoped metadata, never the stored secret.
export type ImageCredential = {
  id: string;
  provider: ImageProvider;
  label: string;
  status: "active" | "revoked";
};

export type ImageCredentialsState =
  | { status: "loading" }
  | { status: "error" }
  | { status: "ready"; credentials: readonly ImageCredential[] };

export type NewImageCredential = { provider: ImageProvider; label: string; apiKey: string };

export type BillingIssue =
  | "platformUnavailable"
  | "credentialsLoading"
  | "credentialsUnavailable"
  | "missingCredential"
  | "chooseCredential"
  | "unavailableCredential";

export type BillingResolution =
  | { billing: ImageBilling; issue: null }
  | { billing: null; issue: BillingIssue };

export function selectImageBillingSource(source: ImageBillingSource): ImageBillingSelection {
  if (source === "platform") return { source };
  return { source: "user", provider: source, credentialId: null };
}

export function resolveImageBilling(
  selection: ImageBillingSelection,
  credentials: ImageCredentialsState,
  platformAvailable: boolean,
): BillingResolution {
  if (selection.source === "platform") {
    return platformAvailable
      ? { billing: { source: "platform" }, issue: null }
      : { billing: null, issue: "platformUnavailable" };
  }
  if (credentials.status === "loading") return { billing: null, issue: "credentialsLoading" };
  if (credentials.status === "error") return { billing: null, issue: "credentialsUnavailable" };

  const active = credentials.credentials.filter(
    credential => credential.provider === selection.provider && credential.status === "active",
  );
  // Do not silently select a different credential, including when there is only one other key.
  if (selection.credentialId === null) {
    return { billing: null, issue: active.length ? "chooseCredential" : "missingCredential" };
  }
  if (!active.some(credential => credential.id === selection.credentialId)) {
    return { billing: null, issue: "unavailableCredential" };
  }
  return {
    billing: { source: "user", provider: selection.provider, credentialId: selection.credentialId },
    issue: null,
  };
}

export function showGpti2Estimate(billing: ImageBilling | null): boolean {
  return billing !== null && (billing.source === "platform" || billing.provider === "gpti2");
}
