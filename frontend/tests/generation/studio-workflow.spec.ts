import { expect, test, type Page } from "../fixtures";
import source from "../../../docs/contracts/fixtures/document-example.json";
import type { DocumentSpec } from "../../src/features/editor/types";
import type { ImageVersion } from "../../src/features/images/api";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const assetId = "33333333-3333-4333-8333-333333333333";
const project = { id: projectId, name: "Project", createdAt: "2026-10-25T00:00:00Z", updatedAt: "2026-10-25T00:00:00Z" };
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=", "base64");

async function studioAPI(page: Page, privateEdit = false) {
  const item = { ...project, id: artifactId, projectId, name: "Artifact", prompt: "", revision: 1 };
  const state = { document: { ...structuredClone(source as DocumentSpec), documentId: artifactId, elements: [] } as DocumentSpec,
    submissions: [] as Record<string, unknown>[], writeAttempts: 0, commits: 0, statusReads: 0,
    job: null as Record<string, unknown> | null, applyStatus: 200, statusCode: 200,
    edit: null as Record<string, unknown> | null, editRequests: [] as Record<string, unknown>[],
    versions: [] as ImageVersion[], versionApplies: [] as string[], versioned: false, releaseResult: Promise.resolve() };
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
    if (path === `${artifact}/jobs/latest`) {
      const kind = new URL(request.url()).searchParams.get("kind");
      return route.fulfill({ json: { job: kind === "edit_image" ? state.edit : state.job } });
    }
    if (path === `${artifact}/image-versions`) {
      const before = new URL(request.url()).searchParams.get("before");
      const versions = state.versions.filter(item => before === null || item.versionNumber < Number(before)).toReversed();
      return route.fulfill({ json: { items: versions.slice(0, 2), nextBefore: versions.length > 2 ? versions[1].versionNumber : null } });
    }
    if (path.startsWith(`${artifact}/image-versions/`) && path.endsWith("/apply")) {
      const versionId = path.split("/").at(-2);
      const version = state.versions.find(item => item.versionId === versionId)!;
      const { targetId, baseRevision } = request.postDataJSON();
      state.versionApplies.push(version.versionId);
      if (baseRevision !== state.document.revision) return route.fulfill({ status: 409, json: { error: { code: "revision_conflict" } } });
      state.document = { ...state.document, revision: baseRevision + 1, elements: state.document.elements.map(element =>
        element.kind === "image" && element.id === targetId ? { ...element, assetId: version.assetId } : element) };
      item.revision = state.document.revision;
      return route.fulfill({ json: state.document });
    }
    if (path === `${artifact}/images/enhance-prompt`) return route.fulfill({ json: { enhancedPrompt: "A refined illustration of a coastal town" } });
    if (privateEdit && path === "/api/v1/me/image-credentials") return route.fulfill({ json: { credentials: [
      { id: "openai-fixture", provider: "openai", label: "Personal keys", status: "active" },
    ] } });
    if (privateEdit && path === `${artifact}/images/edit`) {
      const input = request.postDataJSON();
      state.editRequests.push(input);
      const versionId = crypto.randomUUID();
      const resultAssetId = "33333333-3333-4333-8333-333333333334";
      state.edit = { kind: "edit_image", jobId: crypto.randomUUID(), idempotencyKey: input.idempotencyKey, projectId, artifactId,
        prompt: input.prompt, sourceVersionId: input.sourceVersionId, status: "succeeded", resultAssetId, versionId };
      state.versions.push({ versionId, versionNumber: 2, operation: "edit", parentVersionId: input.sourceVersionId,
        assetId: resultAssetId, assetUrl: `/api/v1/assets/${resultAssetId}`, createdAt: project.createdAt });
      return route.fulfill({ status: 202, json: { ...state.edit, status: "queued" } });
    }
    if (state.edit && path === `/api/v1/jobs/${state.edit.jobId}`) return route.fulfill({ json: state.edit });
    if (path === `${artifact}/images/generate`) {
      const body = request.postDataJSON(); state.submissions.push(body);
      const job: Record<string, unknown> = { ...body, projectId, artifactId, jobId: crypto.randomUUID(), status: "succeeded", resultAssetId: assetId, providerMode: "mock" };
      if (state.versioned) {
        const versionNumber = state.versions.length + 1;
        job.versionId = crypto.randomUUID();
        job.resultAssetId = `33333333-3333-4333-8333-${String(versionNumber).padStart(12, "0")}`;
      }
      state.job = job;
      return route.fulfill({ status: 202, json: { ...job, status: "queued" } });
    }
    const job = state.job;
    if (job && path === `/api/v1/jobs/${job.jobId}`) {
      state.statusReads++;
      await state.releaseResult;
      if (state.statusCode !== 200) return route.fulfill({ status: state.statusCode, json: { error: { code: "dependency_unavailable" } } });
      if (state.versioned && !state.versions.some(item => item.versionId === job.versionId)) {
        state.versions.push({ versionId: String(job.versionId), versionNumber: state.versions.length + 1,
          assetId: String(job.resultAssetId), assetUrl: `/api/v1/assets/${job.resultAssetId}`,
          parentVersionId: null, operation: "generate", createdAt: project.createdAt });
      }
      return route.fulfill({ json: job });
    }
    if (path === `/api/v1/assets/${assetId}` || state.versions.some(version => path === version.assetUrl)) return route.fulfill({ contentType: "image/png", body: png });
    if (path.endsWith("/capabilities")) return route.fulfill({ json: privateEdit
      ? { providerMode: "unavailable", imageGeneration: { available: false, providerMode: "unavailable" },
        imageEdit: { available: false, providerMode: "unavailable", byokProviders: ["openai"] } }
      : { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
    return route.fallback();
  });
  return state;
}

test("studio: pin an older image during generation, reload history, and apply an older version at the current revision", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 390, height: 844 });
  const state = await studioAPI(page);
  state.versioned = true;
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByLabel("What would you like to create?").fill("Three views of the coast");
  await page.getByRole("button", { name: "Generate illustration", exact: true }).click();
  const version = (number: number) => page.getByRole("button", { name: `Version ${number}`, exact: true });
  await expect(version(1)).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "Generate again", exact: true }).click();
  await expect(version(2)).toHaveAttribute("aria-pressed", "true");

  const result = Promise.withResolvers<void>();
  state.releaseResult = result.promise;
  await page.getByRole("button", { name: "Generate again", exact: true }).click();
  await version(2).focus();
  await page.keyboard.press("ArrowLeft");
  await expect(version(1)).toBeFocused();
  await page.keyboard.press("Enter");
  result.resolve();
  await expect(version(3)).toBeVisible();
  await expect(version(1)).toHaveAttribute("aria-pressed", "true");
  expect(state.document.elements.every(element => element.kind !== "image" || element.assetId === null)).toBe(true);

  await page.reload();
  await expect(version(3)).toHaveAttribute("aria-pressed", "true");
  await expect(version(1)).toHaveCount(0);
  await page.getByRole("button", { name: "Load older" }).click();
  await expect(version(1)).toHaveCount(1);
  await expect(version(2)).toHaveCount(1);
  await version(2).click();
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  state.document.revision++;
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await page.getByRole("button", { name: "Reload document", exact: true }).click();
  await expect(version(2)).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByRole("button", { name: "Applied", exact: true })).toBeVisible();
  expect(state.versionApplies).toEqual([state.versions[1].versionId, state.versions[1].versionId]);
  expect(state.document.elements).toMatchObject([{ assetId: state.versions[1].assetId }]);
});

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

test("studio: personal OpenAI edit works with the platform off and saves a separate version", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 390, height: 844 });
  const state = await studioAPI(page, true);
  const original = { versionId: "source-version", versionNumber: 1, parentVersionId: null, operation: "generate" as const,
    assetId, assetUrl: `/api/v1/assets/${assetId}`, createdAt: project.createdAt };
  state.versions.push(original);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByRole("button", { name: "Edit from this image", exact: true }).click();
  await page.getByLabel("What would you like to change?").fill("Change the background to blue");
  const edit = page.getByRole("button", { name: "Edit image", exact: true });
  await expect(edit).toBeDisabled();
  await page.getByRole("combobox", { name: "Edit billing source", exact: true }).selectOption("openai");
  await expect(edit).toBeDisabled();
  await page.getByLabel("Personal API key").selectOption("openai-fixture");
  await edit.click();
  await page.getByRole("button", { name: "View edited image", exact: true }).click();
  await expect(page.getByRole("button", { name: "Version 2" })).toHaveAttribute("aria-pressed", "true");
  expect(state.editRequests).toEqual([{ sourceVersionId: original.versionId, prompt: "Change the background to blue",
    idempotencyKey: expect.any(String), imageBilling: { source: "user", provider: "openai", credentialId: "openai-fixture" } }]);
  await page.reload();
  await expect(page.getByRole("button", { name: "Version 2" })).toBeVisible();
  expect(state.editRequests).toHaveLength(1);
  expect(state.submissions).toHaveLength(0);
  expect(state.versionApplies).toHaveLength(0);
  expect(state.commits).toBe(0);
});
