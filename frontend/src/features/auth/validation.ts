import { APIError } from "@/lib/api/client";

export type AuthMode = "login" | "register";
export type AuthValues = { displayName: string; email: string; password: string; confirmPassword: string };
export type AuthErrors = Partial<Record<keyof AuthValues, string>>;

// Go/bcrypt limits are measured in UTF-8 bytes, including Vietnamese names.
const bytes = (value: string) => new TextEncoder().encode(value).length;

export function validateAuth(values: AuthValues, mode: AuthMode): AuthErrors {
  const errors: AuthErrors = {};
  const email = values.email.trim();
  if (mode === "register") {
    if (!values.displayName.trim()) errors.displayName = "auth.errors.nameRequired";
    else if (bytes(values.displayName.trim()) > 100) errors.displayName = "auth.errors.nameTooLong";
  }
  if (!email) errors.email = "auth.errors.emailRequired";
  else if (bytes(email) > 320 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) errors.email = "auth.errors.emailInvalid";
  if (!values.password) errors.password = "auth.errors.passwordRequired";
  else if (mode === "register") {
    if (Array.from(values.password).length < 8) errors.password = "auth.errors.passwordShort";
    else if (bytes(values.password) > 72) errors.password = "auth.errors.passwordLong";
  }
  if (mode === "register") {
    if (!values.confirmPassword) errors.confirmPassword = "auth.errors.confirmRequired";
    else if (values.password !== values.confirmPassword) errors.confirmPassword = "auth.errors.confirmMismatch";
  }
  return errors;
}

export function authFailure(error: unknown): { fields?: AuthErrors; message?: string } {
  if (!(error instanceof APIError)) return { message: "auth.errors.network" };
  // Transport classification: no HTTP response reached us.
  if (error.code === "network" || error.code === "timeout" || error.status === 0) return { message: "auth.errors.network" };
  if (error.code === "email_exists") return { fields: { email: "auth.errors.emailExists" } };
  if (error.code === "invalid_credentials") return { message: "auth.errors.credentials" };
  if (error.code === "account_disabled") return { message: "auth.errors.disabled" };
  if (error.code === "google_link_expired") return { message: "auth.errors.googleLinkExpired" };
  if (error.code === "google_link_conflict") return { message: "auth.errors.googleLinkConflict" };
  if (error.code === "google_recovery_invalid") return { message: "auth.recovery.invalid" };
  if (error.code === "google_recovery_unavailable") return { message: "auth.recovery.unavailable" };
  if (error.status === 429) return { message: "auth.errors.rateLimit" };
  if (error.status >= 500) return { message: "auth.errors.server" };
  if (error.status === 400 || error.status === 422) return { message: "auth.errors.invalid" };
  return { message: "auth.errors.generic" };
}

export function safeAuthDestination(value?: string): string {
  if (!value || !value.startsWith("/") || value.startsWith("//") || /[\\\x00-\x20]/.test(value)) return "/projects";
  try {
    const url = new URL(value, "https://infocraft.local");
    if (url.origin !== "https://infocraft.local" || /^\/(login|register)(\/|$)/.test(url.pathname)) return "/projects";
    return `${url.pathname}${url.search}${url.hash}`;
  } catch { return "/projects"; }
}
