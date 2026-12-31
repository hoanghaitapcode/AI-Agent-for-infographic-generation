import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { expect, test } from "../fixtures";

test("project search, active navigation and deletion retain unrelated cards and reads", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const alpha = "11111111-1111-4111-8111-111111111111";
  const beta = "22222222-2222-4222-8222-222222222222";
  let items = [alpha, beta].map((id, index) => ({ id, name: index ? "Beta" : "Alpha", createdAt: "2026-11-16T00:00:00Z", updatedAt: "2026-11-16T00:00:00Z" }));
  const reads: string[] = [];
  await page.route("**/api/v1/**", route => {
    const path = new URL(route.request().url()).pathname;
    if (path === "/api/v1/capabilities" && route.request().method() === "GET") return route.fulfill({ json: { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
    const method = route.request().method();
    if (method === "GET") reads.push(path);
    if (path.endsWith("/auth/me")) return route.fulfill({ json: { user: { id: alpha, email: "test@example.com", displayName: "Test" } } });
    if (path.endsWith("/preview")) return route.fulfill({ json: { kind: "empty" } });
    if (method === "DELETE") { items = items.filter(item => !path.endsWith(item.id)); return route.fulfill({ status: 204 }); }
    if (path === "/api/v1/projects") return route.fulfill({ json: { items, limit: 12, offset: 0 } });
    return route.fallback();
  });
  await page.goto("/projects");
  await expect(page.getByText("No content yet")).toHaveCount(2);
  expect(reads.filter(path => path === "/api/v1/projects")).toHaveLength(1);
  const search = page.getByRole("searchbox", { name: "Search loaded projects" });
  await search.fill("Alpha");
  await expect(page.getByRole("heading", { name: "Beta", exact: true })).toHaveCount(0);
  await search.fill("");
  await expect(page.getByText("No content yet")).toHaveCount(2);
  expect(reads.filter(path => path === `/api/v1/projects/${beta}/preview`)).toHaveLength(1);
  const betaCard = await page.getByRole("heading", { name: "Beta", exact: true }).locator("..").locator("..").elementHandle();
  await page.getByRole("link", { name: "Projects", exact: true }).click();
  expect(reads.filter(path => path === "/api/v1/projects")).toHaveLength(1);
  const card = page.locator("article").filter({ has: page.getByRole("heading", { name: "Alpha", exact: true }) });
  await card.getByLabel("Actions for project Alpha", { exact: true }).click();
  await card.getByRole("button", { name: "Delete", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Alpha", exact: true })).toHaveCount(0);
  expect(await betaCard!.evaluate(node => node.isConnected)).toBe(true);
  expect(reads.filter(path => path === "/api/v1/projects")).toHaveLength(1);
  expect(reads.filter(path => path === `/api/v1/projects/${beta}/preview`)).toHaveLength(1);
});

for (const [width, theme] of [[390, "dark"], [1440, "light"]] as const) {
  test(`dashboard shows a saved image and gives empty designs a placeholder at ${width}px in ${theme}`, async ({ page, context, baseURL }, info) => {
    const saved = "11111111-1111-4111-8111-111111111111";
    const empty = "22222222-2222-4222-8222-222222222222";
    const asset = "33333333-3333-4333-8333-333333333333";
    const generated = "66666666-6666-4666-8666-666666666666";
    const imagePath = `/api/v1/assets/${asset}`;
    const png = await readFile(resolve(__dirname, "../../../contracts/fixtures/asset-sample.png"));
    const updatedAt = "2026-11-16T00:00:00Z";
    let assetAvailable = false;
    let generatedResult = false;
    await context.addCookies([
      { name: "infocraft_locale", value: "en", url: baseURL! },
      { name: "infocraft_theme", value: theme, url: baseURL! },
    ]);
    await page.setViewportSize({ width, height: 850 });
    await page.route("**/api/v1/**", route => {
      const path = new URL(route.request().url()).pathname;
      if (path === "/api/v1/capabilities" && route.request().method() === "GET") return route.fulfill({ json: { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
      if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: saved, email: "preview@example.test", displayName: "Preview tester" } } });
      if (path === "/api/v1/projects") return route.fulfill({ json: { items: [
        { id: saved, name: "Saved infographic", createdAt: updatedAt, updatedAt },
        { id: empty, name: "Empty design", createdAt: updatedAt, updatedAt },
        { id: generated, name: "Generated in Studio", createdAt: updatedAt, updatedAt },
      ], limit: 12, offset: 0 } });
      if (path === `/api/v1/projects/${saved}/preview`) return route.fulfill({ json: { kind: "image", assetId: asset } });
      if (path === `/api/v1/projects/${empty}/preview`) return route.fulfill({ json: { kind: "empty" } });
      if (path === `/api/v1/projects/${generated}/preview`) {
        return route.fulfill({ json: generatedResult ? { kind: "image", assetId: asset } : { kind: "empty" } });
      }
      if (path === imagePath) return assetAvailable ? route.fulfill({ contentType: "image/png", body: png }) : route.fulfill({ status: 404 });
      return route.fallback();
    });
    await page.goto("/projects");
    const savedCard = page.getByRole("article", { name: "Saved infographic", exact: true });
    const retry = savedCard.getByRole("button", { name: "Reload preview" });
    await expect(retry).toBeVisible();
    assetAvailable = true;
    await retry.click();
    await expect.poll(() => savedCard.locator("img").evaluate(image => image instanceof HTMLImageElement ? image.naturalWidth : 0)).toBe(360);
    await expect(page.getByRole("article", { name: "Empty design", exact: true }).getByText("No content yet")).toBeVisible();
    const generatedCard = page.getByRole("article", { name: "Generated in Studio", exact: true });
    await expect(generatedCard.getByText("No content yet")).toBeVisible();
    await page.getByRole("link", { name: "Explore templates" }).click();
    await expect(page).toHaveURL(/\/templates$/);
    generatedResult = true;
    await page.getByRole("link", { name: "Back to projects", exact: true }).click();
    await expect(generatedCard.locator("img")).toBeVisible();
    await expect.poll(() => generatedCard.locator("img").evaluate(image => image instanceof HTMLImageElement ? image.naturalWidth : 0)).toBe(360);
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    await page.screenshot({ path: info.outputPath("project-previews.png") });
  });
}
