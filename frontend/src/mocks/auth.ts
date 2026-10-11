import { delay, http, HttpResponse } from "msw";
import type { User } from "@/features/auth/types";

export const mockCredentials = { email: "demo@infocraft.test", password: "Infocraft123!" };
export const mockUser: User = { id: "11111111-1111-4111-8111-111111111111", email: mockCredentials.email, displayName: "Người sáng tạo" };

type SessionStore = { read: () => User | null; write: (user: User | null) => void };
const failure = (status: number, code: string, message: string) => HttpResponse.json({ error: { code, message } }, { status });

// Contract fixtures only: passwords live in memory, never in browser storage.
// Browser mock sessions are public User metadata, not real authentication tokens.
export function createAuthHandlers(session?: SessionStore) {
  const accounts = new Map<string, { user: User; password: string; disabled?: boolean }>([
    [mockCredentials.email, { user: mockUser, password: mockCredentials.password }],
    ["disabled@infocraft.test", { user: { ...mockUser, email: "disabled@infocraft.test" }, password: mockCredentials.password, disabled: true }],
  ]);
  let currentUser: User | null = null;
  const getSession = () => session ? session.read() : currentUser;
  const setSession = (user: User | null) => { currentUser = user; session?.write(user); };
  const readBody = async (request: Request, allowed: string[]) => {
    try {
      const value: unknown = await request.json();
      if (!value || typeof value !== "object" || Array.isArray(value)) return null;
      const body = value as Record<string, unknown>;
      if (Object.keys(body).some(key => !allowed.includes(key)) || allowed.some(key => typeof body[key] !== "string")) return null;
      return body as Record<string, string>;
    } catch { return null; }
  };
  const scenario = (email: string) => {
    if (email === "offline@infocraft.test") return HttpResponse.error();
    if (email === "unavailable@infocraft.test") return failure(500, "internal_error", "Unable to complete the request.");
    if (email === "limited@infocraft.test") return failure(429, "rate_limited", "Too many requests.");
  };

  return [
    http.post("*/api/v1/auth/login", async ({ request }) => {
      await delay(450);
      const body = await readBody(request, ["email", "password"]);
      if (!body) return failure(400, "invalid_json", "Expected a single JSON object with known fields.");
      const email = body.email.trim().toLowerCase();
      const forced = scenario(email);
      if (forced) return forced;
      const account = accounts.get(email);
      if (!account || account.password !== body.password) return failure(401, "invalid_credentials", "Email hoặc mật khẩu không chính xác.");
      if (account.disabled) return failure(401, "account_disabled", "Tài khoản của bạn đã bị vô hiệu hóa.");
      setSession(account.user);
      return HttpResponse.json({ message: "Login successful", user: account.user });
    }),
    http.post("*/api/v1/auth/register", async ({ request }) => {
      await delay(450);
      const body = await readBody(request, ["email", "password", "displayName"]);
      if (!body) return failure(400, "invalid_json", "Expected a single JSON object with known fields.");
      const email = body.email.trim().toLowerCase();
      const displayName = body.displayName.trim();
      const forced = scenario(email);
      if (forced) return forced;
      const bytes = (value: string) => new TextEncoder().encode(value).length;
      if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email) || bytes(email) > 320 || bytes(body.password) < 8 || bytes(body.password) > 72 || !displayName || bytes(displayName) > 100) return failure(400, "invalid_input", "invalid input");
      if (accounts.has(email)) return failure(409, "email_exists", "Email này đã được sử dụng.");
      const user: User = { id: crypto.randomUUID(), email, displayName };
      accounts.set(email, { user, password: body.password });
      setSession(user);
      return HttpResponse.json({ message: "User registered successfully", user }, { status: 201 });
    }),
    http.get("*/api/v1/auth/me", () => {
      const user = getSession();
      return user ? HttpResponse.json({ user }) : failure(401, "unauthenticated", "Authentication required.");
    }),
    http.post("*/api/v1/auth/logout", () => {
      if (!getSession()) return failure(401, "unauthenticated", "Authentication required.");
      setSession(null);
      return HttpResponse.json({ message: "Logged out successfully" });
    }),
  ];
}
