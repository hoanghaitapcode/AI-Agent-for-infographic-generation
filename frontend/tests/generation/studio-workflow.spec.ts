import { expect, test, type Page } from "../fixtures";
import source from "../../../docs/contracts/fixtures/document-example.json";
import type { DocumentSpec } from "../../src/features/editor/types";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const assetId = "33333333-3333-4333-8333-333333333333";
const project = { id: projectId, name: "Project", createdAt: "2026-10-25T00:00:00Z", updatedAt: "2026-10-25T00:00:00Z" };
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=", "base64");

async function studioAPI(page: Page) {
  const item = { ...project, id: artifactId, projectId, name: "Artifact", prompt: "", revision: 1 };
  const state = { document: { ...structuredClone(source as DocumentSpec), documentId: artifactId, elements: [] } as DocumentSpec,
    submissions: [] as Record<string, unknown>[], writeAttempts: 0, commits: 0, statusReads: 0,
    job: null as Record<string, unknown> | null, applyStatus: 200, statusCode: 200 };
  const base = `/api/v1/projects/${projectId}`;
  const artifact = `${base}/artifacts/${artifactId}`;
  await page.route("**/api/v1/**", async route => {
    const request = route.request(); const path = new URL(request.url()).pathname;
    if (path === `${artifact}/planning/workspace` && request.method() === "GET") return route.fulfill({ json: {
      workspace: { projectId, artifactId, version: 0 }, articlePlanning: { enabled: false, schemaVersion: 1 },
    } });
    if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: projectId, displayName: "Studio user", email: "studio@example.com" } } });
    if (path === "/api/v1/projects") return route.fulfill({ json: { items: [project], limit: 12, offset: 0 } });
    if (path === base) return route.fulfill({ json: { project } });
    if (path === `${base}/artifacts`) return route.fulfill({ json: { items: [item] } });
    if (path === artifact) {
      if (request.method() === "PATCH") Object.assign(item, request.postDataJSON());
      return route.fulfill({ json: { artifact: item, document: state.document } });
    }
    if (path === `${artifact}/document`) {
      if (request.method() === "PUT") {
        state.writeAttempts++;
        if (state.commits > 0 && state.applyStatus !== 200) return route.fulfill({ status: state.applyStatus, json: { error: { code: "revision_conflict", message: "Changed elsewhere", currentRevision: 7 } } });
        state.document = { ...request.postDataJSON().spec, revision: state.document.revision + 1 };
        state.commits++; item.revision = state.document.revision;
      }
      return route.fulfill({ json: state.document });
    }
    if (path === `${artifact}/jobs/latest`) return route.fulfill({ json: { job: state.job } });
    if (path === `${artifact}/images/enhance-prompt`) return route.fulfill({ json: { enhancedPrompt: "A refined illustration of a coastal town" } });
    if (path === `${artifact}/images/generate`) {
      const body = request.postDataJSON(); state.submissions.push(body);
      state.job = { ...body, projectId, artifactId, jobId: crypto.randomUUID(), status: "succeeded", resultAssetId: assetId, providerMode: "mock" };
      return route.fulfill({ status: 202, json: { ...state.job, status: "queued" } });
    }
    if (state.job && path === `/api/v1/jobs/${state.job.jobId}`) { state.statusReads++; return route.fulfill(state.statusCode === 200 ? { json: state.job } : { status: state.statusCode, json: { error: { code: "dependency_unavailable" } } }); }
    if (path === `/api/v1/assets/${assetId}`) return route.fulfill({ contentType: "image/png", body: png });
    if (path.endsWith("/capabilities")) return route.fulfill({ json: { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
    return route.fallback();
  });
  return state;
}

test("studio: artifact prompt, refinement, download, confirm apply and reload complete without adding an editor", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const prompt = page.getByLabel("What would you like to create?");
  await prompt.fill("An illustrated coastal town");
  await page.getByRole("button", { name: "Refine with AI", exact: true }).click();
  await expect(prompt).toHaveValue("A refined illustration of a coastal town");
  await page.getByRole("button", { name: "Undo refinement", exact: true }).click();
  await expect(prompt).toHaveValue("An illustrated coastal town");
  await page.getByRole("button", { name: "Generate illustration", exact: true }).click();
  const apply = page.getByRole("button", { name: "Apply to document", exact: true });
  await expect(apply).toBeEnabled();
  const downloadEvent = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download", exact: true }).click();
  const download = await downloadEvent;
  expect(download.suggestedFilename()).toBe(`infocraft-${assetId}.png`);
  expect(await download.failure()).toBeNull();
  expect(state.commits).toBe(1); // The API requires a saved empty target frame before enqueue.
  expect(state.document.elements.every(element => element.kind !== "image" || element.assetId === null)).toBe(true);
  await apply.click();
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  expect(state.commits).toBe(1);
  await apply.click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByRole("button", { name: "Applied", exact: true })).toBeVisible();
  expect(state.commits).toBe(2);
  expect(state.document.elements.some(element => element.kind === "image" && element.assetId === assetId)).toBe(true);
  await page.reload();
  await expect(prompt).toHaveValue("An illustrated coastal town");
  await expect(page.getByRole("button", { name: "Applied", exact: true })).toBeVisible();
  expect(state.submissions).toHaveLength(1);
  expect(state.commits).toBe(2);
  await expect(page.getByTestId("canvas-host-svg")).toHaveCount(0);
});

test("studio: choosing a new frame after generation keeps the result and allows another request", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByLabel("What would you like to create?").fill("An illustrated coastal town");
  await page.getByRole("button", { name: "Generate illustration", exact: true }).click();
  const apply = page.getByRole("button", { name: "Apply to document", exact: true });
  await expect(apply).toBeEnabled();
  const target = page.getByLabel("Add illustration to", { exact: true });
  const originalFrame = await target.inputValue();
  const generateAgain = page.getByRole("button", { name: "Generate again", exact: true });
  const completedJobReads = state.statusReads;
  await target.selectOption("");
  await expect(target).toBeEnabled();
  await expect(generateAgain).toBeEnabled();
  await expect(page.getByRole("img", { name: "Generated illustration", exact: true })).toBeVisible();
  await expect(apply).toBeDisabled();
  expect(state.commits).toBe(1);
  expect(state.submissions).toHaveLength(1);
  expect(state.statusReads).toBe(completedJobReads);

  await target.selectOption(originalFrame);
  await apply.click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByRole("button", { name: "Applied", exact: true })).toBeVisible();
  await target.selectOption("");
  await generateAgain.click();
  await expect(apply).toBeEnabled();
  expect(state.submissions).toHaveLength(2);
  const newFrame = await target.inputValue();
  expect(newFrame).not.toBe(originalFrame);
  expect(state.submissions[1].targetId).toBe(newFrame);
  expect(state.document.elements).toMatchObject([{ id: originalFrame, assetId }, { id: newFrame, assetId: null }]);
});

test("studio: apply conflict preserves prompt and preview without automatic replay", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByLabel("What would you like to create?").fill("Keep this idea");
  await page.getByRole("button", { name: "Generate illustration", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  state.applyStatus = 409;
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Apply this illustration?", exact: true }).getByRole("alert")).toBeVisible();
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(page.getByLabel("What would you like to create?")).toHaveValue("Keep this idea");
  await expect(page.getByRole("img", { name: "Generated illustration", exact: true })).toBeVisible();
  expect(state.commits).toBe(1);
  expect(state.writeAttempts).toBe(2);
  expect(state.document.elements.every(element => element.kind !== "image" || element.assetId === null)).toBe(true);
});

test("studio: interrupted polling recovers with GET only and keeps the original prompt", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page); state.statusCode = 503;
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByLabel("What would you like to create?").fill("A coastal illustration");
  await page.getByRole("button", { name: "Generate illustration", exact: true }).click();
  await expect(page.getByRole("button", { name: "Check status", exact: true })).toBeVisible();
  state.statusCode = 200;
  await page.getByRole("button", { name: "Check status", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  await expect(page.getByLabel("What would you like to create?")).toHaveValue("A coastal illustration");
  expect(state.submissions).toHaveLength(1);
  expect(state.statusReads).toBe(2);
});

for (const locale of ["vi", "en"]) for (const theme of ["light", "dark"]) {
  test(`studio: original two-card layout fits mobile/desktop in ${locale} ${theme}`, async ({ page, context, baseURL }, info) => {
    await context.addCookies([{ name: "infocraft_locale", value: locale, url: baseURL! }, { name: "infocraft_theme", value: theme, url: baseURL! }]);
    await page.emulateMedia({ reducedMotion: "reduce" });
    const state = await studioAPI(page);
    const errors: string[] = [];
    page.on("pageerror", error => errors.push(error.message));
    page.on("console", message => { if (/MISSING_MESSAGE|INVALID_MESSAGE|hydrat/i.test(message.text())) errors.push(message.text()); });
    for (const width of [390, 768, 1440, 1920]) {
      await page.setViewportSize({ width, height: 1000 });
      await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
      await expect(page.getByLabel(locale === "vi" ? "Bạn muốn tạo hình ảnh gì?" : "What would you like to create?")).toBeVisible();
      await expect(page.locator("html")).toHaveAttribute("lang", locale);
      await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      const boxes = await page.locator("#generation-main > div").nth(1).locator(":scope > section").evaluateAll(elements => elements.map(element => { const box = element.getBoundingClientRect(); return { x: box.x, y: box.y, width: box.width }; }));
      expect(boxes).toHaveLength(2);
      if (width >= 1440) { expect(Math.abs(boxes[0].y - boxes[1].y)).toBeLessThan(2); expect(boxes[0].width).toBeGreaterThan(400); }
      else if (width === 390) expect(boxes[1].y).toBeGreaterThan(boxes[0].y);
      if (width === 390 || width === 1920) await page.screenshot({ path: info.outputPath(`studio-${locale}-${theme}-${width}.png`), fullPage: true });
    }
    expect(state.submissions).toHaveLength(0);
    expect(state.commits).toBe(0);
    expect(errors).toEqual([]);
  });
}
