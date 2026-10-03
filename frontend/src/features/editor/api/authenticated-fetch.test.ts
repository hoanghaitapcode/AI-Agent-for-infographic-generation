import { expect, it, vi } from "vitest";
import { createAuthenticatedFetch } from "./authenticated-fetch";

it("preserves caller headers and cancellation, adds CSRF to mutations and returns 401 without redirect", async () => {
  const request = vi.fn<typeof fetch>(async () => new Response("{}", { status: 401 }));
  const client = createAuthenticatedFetch(request, () => "csrf-test");
  const signal = new AbortController().signal;
  const response = await client("/api/v1/projects/a/document", { method: "PUT", headers: { "Content-Type": "application/json" }, signal });
  expect(response.status).toBe(401);
  const init = request.mock.calls[0][1]!;
  expect(init.signal).toBe(signal);
  expect(init.credentials).toBe("same-origin");
  expect(new Headers(init.headers).get("Content-Type")).toBe("application/json");
  expect(new Headers(init.headers).get("X-CSRF-Token")).toBe("csrf-test");
  await client("/api/v1/auth/me");
  expect(new Headers(request.mock.calls[1][1]?.headers).has("X-CSRF-Token")).toBe(false);
});
