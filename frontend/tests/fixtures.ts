import { test as base, expect } from "@playwright/test";
import type { Page } from "@playwright/test";

export { expect };
export type { Page } from "@playwright/test";

export async function stubPublicAPI(page: Page) {
  await page.route(url => ["/api/v1/auth/me", "/api/v1/projects", "/api/v1/capabilities"].includes(url.pathname), route => {
    if (route.request().method() !== "GET") return route.fallback();
    const path = new URL(route.request().url()).pathname;
    if (path === "/api/v1/auth/me") return route.fulfill({ status: 401, json: { error: { code: "unauthenticated", message: "Authentication required." } } });
    if (path === "/api/v1/projects") return route.fulfill({ json: { items: [], limit: 12, offset: 0 } });
    return route.fulfill({ json: { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
  });
}

// Per-test page routes take precedence; fallback reaches this context-wide guard,
// including popups/new pages. Never fall through to a real backend by accident.
export const test = base.extend<{ apiGuard: void }>({
  apiGuard: [async ({ context }, use) => {
    const unmatched = new Set<string>();
    await context.route(url => url.pathname === "/api" || url.pathname.startsWith("/api/"), async route => {
      const request = route.request();
      // No query, headers, cookies or request bodies in failure reports.
      unmatched.add(`${request.method()} ${new URL(request.url()).pathname}`);
      await route.fulfill({ status: 503, json: { error: { code: "fixture_unhandled", message: "Undeclared test fixture." } } });
    });
    await use();
    expect([...unmatched], `Unmocked API requests: ${[...unmatched].join(", ")}`).toEqual([]);
  }, { auto: true }],
});
