// @vitest-environment node
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from "vitest";
import { setupServer } from "msw/node";
import { createAuthHandlers, mockCredentials } from "@/mocks/auth";

const server = setupServer();
const base = "http://localhost:3000/api/v1/auth";
const post = (path: string, body: unknown) => fetch(`${base}/${path}`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
beforeEach(() => server.use(...createAuthHandlers()));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

describe("MSW auth contracts", () => {
  it("creates a session on login and clears it on logout", async () => {
    expect((await fetch(`${base}/me`)).status).toBe(401);
    const response = await post("login", mockCredentials);
    expect(response.status).toBe(200);
    expect(await response.json()).toMatchObject({ user: { email: mockCredentials.email } });
    expect((await fetch(`${base}/me`)).status).toBe(200);
    await post("logout", {});
    expect((await fetch(`${base}/me`)).status).toBe(401);
  });
  it("registers, normalizes fields, issues a session and rejects duplicate email", async () => {
    const body = { email: " NEW@example.com ", password: "pass1234", displayName: " Nguyễn An " };
    const response = await post("register", body);
    expect(response.status).toBe(201);
    expect(await response.json()).toMatchObject({ user: { email: "new@example.com", displayName: "Nguyễn An" } });
    expect((await fetch(`${base}/me`)).status).toBe(200);
    const duplicate = await post("register", body);
    expect(duplicate.status).toBe(409);
    expect(await duplicate.json()).toMatchObject({ error: { code: "email_exists" } });
    await post("logout", {});
    expect((await post("login", { email: "new@example.com", password: body.password })).status).toBe(200);
  });
  it("distinguishes wrong credentials, disabled accounts and server failures", async () => {
    for (const [email, code, status] of [["wrong@example.com", "invalid_credentials", 401], ["disabled@infocraft.test", "account_disabled", 401], ["unavailable@infocraft.test", "internal_error", 500]] as const) {
      const response = await post("login", { ...mockCredentials, email });
      expect(response.status).toBe(status);
      expect(await response.json()).toMatchObject({ error: { code } });
    }
  });
  it("rejects unknown fields and UTF-8 input over the backend limit", async () => {
    expect((await post("login", { ...mockCredentials, ownerId: "not-allowed" })).status).toBe(400);
    expect((await post("register", { email: "new@example.com", password: "ệ".repeat(25), displayName: "An" })).status).toBe(400);
  });
});
