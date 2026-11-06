import { apiClient } from "@/lib/api/client";
import type { User, LoginCredentials, RegisterCredentials, AuthResponse } from "./types";
import { announceSessionChange } from "./session-change";

export async function login(credentials: LoginCredentials, signal?: AbortSignal): Promise<User> {
  const data = await apiClient<AuthResponse>("/api/v1/auth/login", {
    method: "POST",
    body: JSON.stringify(credentials),
    signal,
  });
  announceSessionChange();
  return data.user;
}

export async function register(credentials: RegisterCredentials, signal?: AbortSignal): Promise<User> {
  const data = await apiClient<AuthResponse>("/api/v1/auth/register", {
    method: "POST",
    body: JSON.stringify(credentials),
    signal,
  });
  announceSessionChange();
  return data.user;
}

export async function getMe(signal?: AbortSignal): Promise<User> {
  const data = await apiClient<{ user: User }>("/api/v1/auth/me", {
    method: "GET",
    cache: "no-store",
    signal,
  });
  return data.user;
}

export async function logout(signal?: AbortSignal): Promise<void> {
  await apiClient<{ message: string }>("/api/v1/auth/logout", {
    method: "POST",
    signal,
  });
  announceSessionChange(true);
}
