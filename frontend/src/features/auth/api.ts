import { apiClient, APIError } from "@/lib/api/client";
import type { User, LoginCredentials, RegisterCredentials, AuthResponse } from "./types";
import { announceSessionChange } from "./session-change";
import { sessionIdentity } from "./session-identity";

function verifiedUser(value: unknown): User {
  const user = typeof value === "object" && value !== null ? value as Record<string, unknown> : null;
  if (!user || typeof user.id !== "string" || !user.id.trim() || typeof user.email !== "string" || typeof user.displayName !== "string") {
    throw new Error("Invalid session identity response.");
  }
  return { id: user.id, email: user.email, displayName: user.displayName };
}

export async function login(credentials: LoginCredentials, signal?: AbortSignal): Promise<User> {
  const data = await apiClient<AuthResponse>("/api/v1/auth/login", {
    method: "POST",
    body: JSON.stringify(credentials),
    signal,
  });
  signal?.throwIfAborted();
  const user = verifiedUser(data.user);
  sessionIdentity.begin(user.id, user);
  announceSessionChange();
  return user;
}

export async function register(credentials: RegisterCredentials, signal?: AbortSignal): Promise<User> {
  const data = await apiClient<AuthResponse>("/api/v1/auth/register", {
    method: "POST",
    body: JSON.stringify(credentials),
    signal,
  });
  signal?.throwIfAborted();
  const user = verifiedUser(data.user);
  sessionIdentity.begin(user.id, user);
  announceSessionChange();
  return user;
}

export async function getMe(signal?: AbortSignal): Promise<User> {
  const epoch = sessionIdentity.getSnapshot().epoch;
  try {
    const data = await apiClient<{ user: User }>("/api/v1/auth/me", {
      method: "GET",
      cache: "no-store",
      signal,
    });
    signal?.throwIfAborted();
    const user = verifiedUser(data.user);
    if (!sessionIdentity.verify(user.id, epoch, user)) throw new Error("Session changed during identity lookup.");
    return user;
  } catch (error) {
    if (sessionIdentity.getSnapshot().epoch !== epoch) throw new Error("Session changed during identity lookup.", { cause: error });
    if (error instanceof APIError && error.status === 401) sessionIdentity.end(epoch);
    throw error;
  }
}

export async function logout(signal?: AbortSignal): Promise<boolean> {
  const epoch = sessionIdentity.getSnapshot().epoch;
  await apiClient<{ message: string }>("/api/v1/auth/logout", {
    method: "POST",
    signal,
  });
  signal?.throwIfAborted();
  const confirmed = sessionIdentity.end(epoch);
  announceSessionChange(confirmed);
  return confirmed;
}
