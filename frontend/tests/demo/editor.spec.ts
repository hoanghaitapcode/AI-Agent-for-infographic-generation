import { expect, test } from "@playwright/test";

test("projects keeps the real login boundary when no session exists", async ({ page }) => {
  await page.route("**/api/v1/auth/me", route => route.fulfill({
    status: 401, json: { error: { code: "unauthenticated", message: "Authentication required." } },
  }));
  await page.goto("/projects");
  await expect(page).toHaveURL(/\/login$/);
});
