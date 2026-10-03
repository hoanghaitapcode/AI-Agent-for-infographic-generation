import { apiClient } from "@/lib/api/client";
import type { User, LoginCredentials, RegisterCredentials, AuthResponse } from "./types";

export async function login(credentials: LoginCredentials): Promise<User> {
  const data = await apiClient<AuthResponse>("/api/v1/auth/login", {
    method: "POST",
    body: JSON.stringify(credentials),
  });
  return data.user;
}

export async function register(credentials: RegisterCredentials): Promise<User> {
  const data = await apiClient<AuthResponse>("/api/v1/auth/register", {
    method: "POST",
    body: JSON.stringify(credentials),
  });
  return data.user;
}

export async function getMe(): Promise<User> {
  const data = await apiClient<{ user: User }>("/api/v1/auth/me", {
    method: "GET",
  });
  return data.user;
}

export async function logout(): Promise<void> {
  await apiClient<{ message: string }>("/api/v1/auth/logout", {
    method: "POST",
  });
}
