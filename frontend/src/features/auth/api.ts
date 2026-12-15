import { APIError, readJsonObject, requestJson } from "@/lib/api/client";
import type { User, LoginCredentials, RegisterCredentials } from "./types";
import { announceSessionChange } from "./session-change";
import { sessionIdentity } from "./session-identity";

let identityRead = 0;
let minimumIdentityRead = 0;

function verifiedUser(value: unknown): User {
  const user = readJsonObject(readJsonObject(value).user);
  if (typeof user.id !== "string" || !user.id.trim() || typeof user.email !== "string" || typeof user.displayName !== "string") {
    throw new Error("Invalid session identity response.");
  }
  return { id: user.id, email: user.email, displayName: user.displayName };
}

async function authenticate(path: string, credentials: object, signal?: AbortSignal): Promise<User> {
  const authenticated = await requestJson(path, { method: "POST", body: credentials, signal }, verifiedUser);
  signal?.throwIfAborted();
  // The POST body can arrive after another tab has replaced the session cookie.
  try {
    return await readSession(signal, authenticated.id);
  } finally {
    announceSessionChange();
  }
}

export function login(credentials: LoginCredentials, signal?: AbortSignal): Promise<User> {
  return authenticate("/api/v1/auth/login", credentials, signal);
}

export function register(credentials: RegisterCredentials, signal?: AbortSignal): Promise<User> {
  return authenticate("/api/v1/auth/register", credentials, signal);
}

const googleRecoveryPath = "/api/v1/auth/login/google-recovery";

export async function sendGoogleRecovery(signal?: AbortSignal): Promise<void> {
  await requestJson(googleRecoveryPath, { method: "POST", body: { action: "send" }, signal }, () => undefined);
}

export function verifyGoogleRecovery(code: string, signal?: AbortSignal): Promise<User> {
  return authenticate(googleRecoveryPath, { action: "verify", code }, signal);
}

export function getMe(signal?: AbortSignal): Promise<User> {
  return readSession(signal);
}

async function readSession(signal?: AbortSignal, authenticatedUserId?: string): Promise<User> {
  const epoch = sessionIdentity.getSnapshot().epoch;
  const read = ++identityRead;
  // A lookup dispatched before a successful auth POST may have sent the old cookie.
  if (authenticatedUserId) minimumIdentityRead = read;
  const isCurrent = () => sessionIdentity.getSnapshot().epoch === epoch && read >= minimumIdentityRead;
  try {
    const user = await requestJson("/api/v1/auth/me", { signal }, verifiedUser);
    signal?.throwIfAborted();
    if (!isCurrent()) {
      const confirmed = sessionIdentity.getSnapshot().user;
      if (read < minimumIdentityRead && confirmed?.id === user.id) return confirmed;
      throw new Error("Session changed during identity lookup.");
    }
    minimumIdentityRead = read;
    if (user.id === authenticatedUserId && user.id === sessionIdentity.getSnapshot().userId) {
      sessionIdentity.begin(user.id, user);
    } else {
      sessionIdentity.verify(user.id, epoch, user);
    }
    return user;
  } catch (error) {
    if (!isCurrent()) throw new Error("Session changed during identity lookup.", { cause: error });
    if (error instanceof APIError && error.status === 401) {
      minimumIdentityRead = read;
      sessionIdentity.end(epoch);
    }
    throw error;
  }
}

export async function logout(signal?: AbortSignal): Promise<boolean> {
  const epoch = sessionIdentity.getSnapshot().epoch;
  await requestJson("/api/v1/auth/logout", { method: "POST", signal }, () => undefined);
  signal?.throwIfAborted();
  const confirmed = sessionIdentity.end(epoch);
  announceSessionChange(confirmed);
  return confirmed;
}
