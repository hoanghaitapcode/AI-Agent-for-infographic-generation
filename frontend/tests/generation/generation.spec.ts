import { expect, test, type Page } from "../fixtures";
import source from "../../../docs/contracts/fixtures/document-example.json";

const projectId = "11111111-1111-4111-8111-111111111111";
const jobId = "22222222-2222-4222-8222-222222222222";
const assetId = "33333333-3333-4333-8333-333333333333";

async function mockAPI(page: Page, failFirst = false) {
  let document = { ...structuredClone(source), elements: [] as typeof source.elements };
  const requests: Record<string, unknown>[] = [];
  const saves: typeof document[] = [];
  await page.route("**/api/v1/**", async route => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/me")) return route.fulfill({ json: { user: { id: projectId, displayName: "Alex", email: "alex@example.com" } } });
    if (path.endsWith("/capabilities")) return route.fulfill({ json: { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
    if (path.endsWith("/document")) {
      if (route.request().method() === "PUT") {
        document = { ...route.request().postDataJSON().spec, revision: document.revision + 1 };
        saves.push(document);
      }
      return route.fulfill({ json: document });
    }
    if (path.endsWith("/images/enhance-prompt")) return route.fulfill({
      json: { originalPrompt: route.request().postDataJSON().prompt, enhancedPrompt: "A vibrant illustrated garden with soft light" },
    });
    if (path.endsWith("/images/generate")) {
      const body = route.request().postDataJSON();
      requests.push(body);
      if (failFirst && requests.length === 1) return route.fulfill({ status: 503, json: { error: { code: "temporarily_unavailable", message: "Try again" } } });
      return route.fulfill({ json: { ...body, projectId, jobId, status: "queued" } });
    }
    if (path.endsWith(`/jobs/${jobId}`)) return route.fulfill({ json: { ...requests.at(-1)!, projectId, jobId, status: "succeeded", resultAssetId: assetId } });
    if (path.endsWith(`/assets/${assetId}`)) return route.fulfill({ contentType: "image/png", body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=", "base64") });
    if (path === "/api/v1/projects") return route.fulfill({ json: { items: [{ id: projectId, name: "A greener tomorrow", createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z" }], limit: 12, offset: 0 } });
    if (path === `/api/v1/projects/${projectId}`) return route.fulfill({ json: { project: { id: projectId, name: "A greener tomorrow", createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z" } } });
    if (path === `/api/v1/projects/${projectId}/preview`) return route.fulfill({ json: { kind: "empty" } });
    return route.fallback();
  });
  return { requests, saves };
}

test("sends the prompt and image options and applies the result after confirmation", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 1440, height: 1000 });
  const errors: string[] = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("console", message => { if (/MISSING_MESSAGE|INVALID_MESSAGE|hydrat/i.test(message.text())) errors.push(message.text()); });
  const api = await mockAPI(page);
  await page.goto(`/projects/${projectId}/generate`);
  await expect(page).toHaveURL(new RegExp(`/projects/${projectId}/generate$`));
  await expect(page.getByRole("heading", { name: "Image Studio" })).toBeVisible();
  await expect(page.getByLabel("Aspect ratio").locator("option:checked")).toHaveText("1:1 (Square)");
  await expect(page.getByRole("button", { name: /^Standard/, pressed: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Generate 1 image", exact: true })).toBeDisabled();
  await expect(page.getByRole("button", { name: "Continue", exact: true })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Minimal", exact: true })).toHaveCount(0);
  const prompt = "A calm illustration of a greener city, soft green colors";
  await page.getByLabel("What would you like to create?").fill(prompt);
  await page.screenshot({ path: info.outputPath("studio-desktop.png"), fullPage: true });
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  expect(api.requests).toHaveLength(1);
  expect(api.requests[0]).toMatchObject({ prompt, locale: "en", size: "1024x1024", quality: "low" });
  expect(Object.keys(api.requests[0]).sort()).toEqual(["baseRevision", "idempotencyKey", "locale", "prompt", "quality", "size", "targetId"]);
  expect(api.saves).toHaveLength(1);
  const frame = api.saves[0].elements.at(-1)!.frame;
  expect(frame.width).toBe(frame.height);
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  expect(api.saves).toHaveLength(1);
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByText("Applied", { exact: true })).toBeVisible();
  expect(api.saves).toHaveLength(2);
  expect(errors).toEqual([]);
});

test("Vietnamese studio fits mobile and examples fill the editable prompt", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "vi", url: baseURL! }]);
  await page.setViewportSize({ width: 390, height: 844 });
  await mockAPI(page);
  await page.goto(`/projects/${projectId}/generate`);
  await page.getByRole("button", { name: "Thành phố xanh", exact: true }).click();
  await expect(page.getByLabel("Bạn muốn tạo hình ảnh gì?")).toHaveValue(/Một thành phố xanh/);
  await page.getByLabel("Bạn muốn tạo hình ảnh gì?").fill("Một thành phố xanh bên bờ biển");
  await expect(page.getByRole("button", { name: "Tạo 1 ảnh", exact: true })).toBeEnabled();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await page.screenshot({ path: info.outputPath("studio-mobile.png"), fullPage: true });
});

for (const choice of ["undo", "keep"]) test(`an uncertain request survives reload and retries with the same prompt and key after Enhance (${choice})`, async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const api = await mockAPI(page, true);
  await page.goto(`/projects/${projectId}/generate`);
  const posts: string[] = [];
  page.on("request", request => {
    const path = new URL(request.url()).pathname;
    if (request.method() === "POST" && path.startsWith("/api/v1/")) posts.push(path.split("/").pop()!);
  });
  const input = page.getByLabel("What would you like to create?");
  const original = "An illustrated garden";
  const enhanced = "A vibrant illustrated garden with soft light";
  const selected = choice === "undo" ? original : enhanced;
  await input.fill(original);
  await page.getByRole("button", { name: "Refine with AI", exact: true }).click();
  await expect(input).toHaveValue(enhanced);
  if (choice === "undo") await page.getByRole("button", { name: "Undo refinement", exact: true }).click();
  await expect(input).toHaveValue(selected);
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  await expect(page.getByRole("button", { name: "Retry same request", exact: true })).toBeEnabled();
  await page.reload();
  await expect(input).toHaveValue(selected);
  await expect(page.getByLabel("What would you like to create?")).toBeDisabled();
  await page.getByRole("button", { name: "Retry same request", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  expect(posts).toEqual(["enhance-prompt", "generate", "generate"]);
  expect(api.requests).toHaveLength(2);
  expect(api.requests[0]).toMatchObject({ prompt: selected, idempotencyKey: expect.any(String) });
  expect(api.requests[1]).toEqual(api.requests[0]);
  expect(api.saves).toHaveLength(1);
});

test("refinement is explicit, undoable, and the entire 10000-character prompt remains usable", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const api = await mockAPI(page);
  await page.goto(`/projects/${projectId}/generate`);
  const input = page.getByLabel("What would you like to create?");
  await input.fill("An illustrated garden");
  await page.getByRole("button", { name: "Refine with AI", exact: true }).click();
  await expect(input).toHaveValue("A vibrant illustrated garden with soft light");
  await page.getByRole("button", { name: "Undo refinement", exact: true }).click();
  await expect(input).toHaveValue("An illustrated garden");
  const prompt = "a".repeat(10000);
  await input.fill(prompt + "b");
  await expect(page.getByRole("button", { name: "Generate 1 image", exact: true })).toBeDisabled();
  expect(api.requests).toEqual([]);
  await input.fill(prompt);
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  expect(api.requests[0].prompt).toBe(prompt);
});
