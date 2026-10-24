import { test } from "../fixtures";

// Intentionally incomplete HTTP fixture, run only by fixture-policy.test.mjs.
test("unmocked API cannot silently pass", async ({ page }) => {
  await page.goto("/login");
  await page.evaluate(async () => {
    await fetch("/api/v1/r14-unmocked?token=r14-fixture-query-sentinel");
  });
});
