import { expect, test } from "../fixtures";
import source from "../../../docs/contracts/fixtures/document-example.json";

test("project search, active navigation and deletion retain unrelated cards and reads", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const alpha = "11111111-1111-4111-8111-111111111111";
  const beta = "22222222-2222-4222-8222-222222222222";
  let items = [alpha, beta].map((id, index) => ({ id, name: index ? "Beta" : "Alpha", createdAt: "2026-11-16T00:00:00Z", updatedAt: "2026-11-16T00:00:00Z" }));
  const reads: string[] = [];
  await page.route("**/api/v1/**", route => {
    const path = new URL(route.request().url()).pathname;
    const method = route.request().method();
    if (method === "GET") reads.push(path);
    if (path.endsWith("/auth/me")) return route.fulfill({ json: { user: { id: alpha, email: "test@example.com", displayName: "Test" } } });
    if (path.endsWith("/artifacts")) return route.fulfill({ json: {
      items: path.includes(beta) ? [{ id: source.documentId }] : [],
    } });
    if (path.endsWith("/document")) return route.fulfill({ json: { ...source, elements: source.elements.filter(element => element.kind === "image") } });
    if (method === "DELETE") { items = items.filter(item => !path.endsWith(item.id)); return route.fulfill({ status: 204 }); }
    if (path === "/api/v1/projects") return route.fulfill({ json: { items, limit: 12, offset: 0 } });
    return route.fallback();
  });
  await page.goto("/projects");
  await expect(page.getByText("No content yet")).toHaveCount(2);
  await expect(page.getByText("0 artifacts", { exact: true })).toBeVisible();
  await expect(page.getByText("1 artifact", { exact: true })).toBeVisible();
  expect(reads.filter(path => path === "/api/v1/projects")).toHaveLength(1);
  expect(reads).not.toContain(`/api/v1/projects/${alpha}/document`);
  const search = page.getByRole("searchbox", { name: "Search loaded projects" });
  await search.fill("Alpha");
  await expect(page.getByRole("heading", { name: "Beta", exact: true })).toHaveCount(0);
  await search.fill("");
  await expect(page.getByText("No content yet")).toHaveCount(2);
  expect(reads.filter(path => path === `/api/v1/projects/${beta}/document`)).toHaveLength(1);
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
  expect(reads.filter(path => path === `/api/v1/projects/${beta}/document`)).toHaveLength(1);
  expect(reads.filter(path => path === `/api/v1/projects/${beta}/artifacts`)).toHaveLength(1);
});

test("a project thumbnail shows the saved image from an artifact with content", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const projectId = "11111111-1111-4111-8111-111111111111";
  const assetId = "33333333-3333-4333-8333-333333333333";
  const assetPath = `/api/v1/assets/${assetId}`;
  const base = `/api/v1/projects/${projectId}`;
  const oldestFrame = source.elements.find(element => element.kind === "image")!;
  const project = { id: projectId, name: "Thumbnail project", createdAt: "2026-11-16T00:00:00Z", updatedAt: "2026-11-20T00:00:00Z" };
  const reads: string[] = [];
  await page.route("**/api/v1/**", route => {
    const path = new URL(route.request().url()).pathname;
    reads.push(path);
    if (path.endsWith("/auth/me")) return route.fulfill({ json: { user: { id: projectId, email: "test@example.com", displayName: "Test" } } });
    if (path === "/api/v1/projects") return route.fulfill({ json: { items: [project], limit: 12, offset: 0 } });
    if (path === `${base}/document`) return route.fulfill({ json: { ...source, elements: [oldestFrame] } });
    if (path === `${base}/artifacts`) return route.fulfill({ json: { items: [
      { id: "55555555-5555-4555-8555-555555555555", name: "New empty artifact" },
      { id: "44444444-4444-4444-8444-444444444444", name: "Saved illustration", previewAssetId: assetId },
    ] } });
    if (path === assetPath) return route.fulfill({
      contentType: "image/png",
      body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=", "base64"),
    });
    return route.fallback();
  });
  await page.goto("/projects");
  const card = page.locator("article").filter({ has: page.getByRole("heading", { name: project.name, exact: true }) });
  const image = card.locator("img");
  await expect(image).toBeVisible();
  expect(await image.evaluate(node => (node as HTMLImageElement).src)).toBe(new URL(assetPath, baseURL!).href);
  await expect.poll(() => image.evaluate(node => (node as HTMLImageElement).naturalWidth)).toBeGreaterThan(0);
  await expect(card.locator("h2 + p")).toHaveText("2 artifacts");
  const frame = card.getByRole("link", { name: `Open project ${project.name}`, exact: true }).locator("..");
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    const bounds = await frame.boundingBox();
    expect(bounds!.width / bounds!.height).toBeCloseTo(4 / 3, 2);
    await expect(image).toHaveCSS("object-fit", "contain");
  }
  expect(reads.filter(path => path === `${base}/artifacts`)).toHaveLength(1);
  expect(reads).not.toContain(`${base}/document`);
});
