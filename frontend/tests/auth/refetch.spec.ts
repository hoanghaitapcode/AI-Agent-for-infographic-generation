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
    if (path.endsWith("/document")) return route.fulfill({ json: { ...source, elements: [] } });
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
});
