import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { expect, test, type Page } from "../fixtures";
import source from "../../../docs/contracts/fixtures/document-example.json";
import type { DocumentSpec } from "../../src/features/editor/types";
import type { ImageVersion } from "../../src/features/images/api";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const assetId = "33333333-3333-4333-8333-333333333333";
const projectFixture = { id: projectId, name: "Project", createdAt: "2026-10-25T00:00:00Z", updatedAt: "2026-10-25T00:00:00Z" };

async function studioAPI(page: Page, privateEdit = false) {
  const png = await readFile(resolve(__dirname, "../../../contracts/fixtures/asset-sample.png"));
  const project = { ...projectFixture };
  const item = { ...project, id: artifactId, projectId, name: "Artifact", prompt: "", revision: 1 };
  const state = { document: { ...structuredClone(source as DocumentSpec), documentId: artifactId, elements: [] } as DocumentSpec,
    submissions: [] as Record<string, unknown>[], writeAttempts: 0, commits: 0, statusReads: 0,
    job: null as Record<string, unknown> | null, editJob: null as Record<string, unknown> | null, applyStatus: 200, statusCode: 200,
    projectCreated: true, designCreated: true, editRequests: [] as Record<string, unknown>[],
    versions: [] as ImageVersion[], versionApplies: [] as string[], versioned: false, sharedAsset: false, releaseResult: Promise.resolve() };
  const base = `/api/v1/projects/${projectId}`;
  const artifact = `${base}/artifacts/${artifactId}`;
  await page.route("**/api/v1/**", async route => {
    const request = route.request(); const path = new URL(request.url()).pathname;
    if (path === `${artifact}/planning/workspace` && request.method() === "GET") return route.fulfill({ json: {
      workspace: { projectId, artifactId, version: 0 }, articlePlanning: { enabled: false, schemaVersion: 1 },
    } });
    if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: projectId, displayName: "Studio user", email: "studio@example.com" } } });
    if (path === "/api/v1/projects") {
      if (request.method() === "POST") {
        state.projectCreated = true;
        project.name = request.postDataJSON().name;
        return route.fulfill({ status: 201, json: { project, document: state.document } });
      }
      return route.fulfill({ json: { items: state.projectCreated ? [project] : [], limit: 12, offset: 0 } });
    }
    if (path === base) return route.fulfill({ json: { project } });
    if (path === `${base}/preview`) return route.fulfill({ json: { kind: "empty" } });
    if (path === `${base}/artifacts`) {
      if (request.method() === "POST") {
        state.designCreated = true;
        item.name = request.postDataJSON().name;
        return route.fulfill({ status: 201, json: { artifact: item, document: state.document } });
      }
      return route.fulfill({ json: { items: state.designCreated ? [item] : [] } });
    }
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
      return route.fulfill({ json: { job: kind === "edit_image" ? state.editJob : state.job } });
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
        element.kind === "image" && element.id === targetId ? { ...element, assetId: version.assetId, imageVersionId: version.versionId } : element) };
      item.revision = state.document.revision;
      return route.fulfill({ json: state.document });
    }
    if (path === `${artifact}/images/enhance-prompt`) return route.fulfill({
      json: { originalPrompt: request.postDataJSON().prompt, enhancedPrompt: "A refined illustration of a coastal town" },
    });
    if (privateEdit && path === "/api/v1/me/image-credentials") return route.fulfill({ json: { credentials: [
      { id: "openai-fixture", provider: "openai", label: "Personal keys", status: "active" },
    ] } });
    if (path === `${artifact}/images/generate`) {
      const body = request.postDataJSON(); state.submissions.push(body);
      const job: Record<string, unknown> = { ...body, projectId, artifactId, jobId: crypto.randomUUID(), status: "succeeded", resultAssetId: assetId, providerMode: "mock" };
      if (state.versioned) {
        const versionNumber = state.versions.length + 1;
        job.versionId = crypto.randomUUID();
        job.resultAssetId = state.sharedAsset ? assetId : `33333333-3333-4333-8333-${String(versionNumber).padStart(12, "0")}`;
      }
      state.job = job;
      return route.fulfill({ status: 202, json: { ...job, status: "queued" } });
    }
    if (path === `${artifact}/images/edit`) {
      const body = request.postDataJSON();
      state.editRequests.push(body);
      const versionNumber = state.versions.length + 1;
      const resultAssetId = `33333333-3333-4333-8333-${String(versionNumber).padStart(12, "0")}`;
      state.editJob = { ...body, projectId, artifactId, kind: "edit_image", jobId: crypto.randomUUID(),
        status: "succeeded", resultAssetId, versionId: crypto.randomUUID() };
      return route.fulfill({ status: 202, json: { ...state.editJob, status: "queued" } });
    }
    const editJob = state.editJob;
    if (editJob && path === `/api/v1/jobs/${editJob.jobId}`) {
      if (!state.versions.some(version => version.versionId === editJob.versionId)) {
        state.versions.push({ versionId: String(editJob.versionId), versionNumber: state.versions.length + 1,
          assetId: String(editJob.resultAssetId), assetUrl: `/api/v1/assets/${editJob.resultAssetId}`,
          parentVersionId: String(editJob.sourceVersionId), operation: "edit", createdAt: project.createdAt });
      }
      return route.fulfill({ json: editJob });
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

test("Style gallery preserves the draft and only submits on Generate", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  await page.route("**/api/v1/capabilities", route => route.fulfill({ json: {
    providerMode: "mock", imageGeneration: { available: true, providerMode: "mock", styles: [{ id: "chalkboard", vi: "Bảng phấn", en: "Chalkboard", group: 2, recommendedLayout: "linear-progression" }] },
  } }));
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const posts: string[] = [];
  page.on("request", request => {
    const path = new URL(request.url()).pathname;
    if (request.method() === "POST" && path.startsWith("/api/v1/")) posts.push(path);
  });
  await page.locator("#generation-prompt").fill("Bóng đá");
  const open = page.getByRole("button", { name: "View all (1)" });
  await open.click();
  const gallery = page.getByRole("dialog", { name: "Style gallery" });
  await gallery.getByRole("searchbox").fill("bang phan");
  await gallery.getByRole("button", { name: "Chalkboard" }).click();
  await page.keyboard.press("Escape");
  await expect(open).toBeFocused();
  await expect(page.getByRole("button", { name: "Chalkboard" })).toHaveAttribute("aria-pressed", "false");
  const saved = page.waitForResponse(r => r.request().method() === "PATCH" && r.request().postDataJSON().styleId === "chalkboard");
  await page.getByRole("button", { name: "Chalkboard" }).click();
  await saved;
  await page.reload();
  await expect(page.getByRole("button", { name: "Chalkboard" })).toHaveAttribute("aria-pressed", "true");
  expect(state.submissions).toHaveLength(0);
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  await expect.poll(() => state.submissions.length).toBe(1);
  expect(state.submissions[0]).toMatchObject({ prompt: "Bóng đá", styleId: "chalkboard" });
  expect(posts).toHaveLength(1);
});

for (const [width, theme] of [[390, "dark"], [390, "light"], [1440, "dark"]] as const) {
  test(`create a project, edit an image, browse history and export at ${width}px in ${theme} mode`, async ({ page, context, baseURL }, info) => {
    await context.addCookies([
      { name: "infocraft_locale", value: "en", url: baseURL! },
      { name: "infocraft_theme", value: theme, url: baseURL! },
    ]);
    await page.setViewportSize({ width, height: 900 });
    await page.emulateMedia({ reducedMotion: "reduce" });
    const state = await studioAPI(page);
    const sourceText = (source as DocumentSpec).elements.find(element => element.kind === "text")!;
    state.projectCreated = false;
    state.designCreated = false;
    state.versioned = true;
    const checkLayout = async () => {
      await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    };

    await page.goto("/projects");
    await page.getByRole("button", { name: "Create new project", exact: true }).first().click();
    await page.getByLabel("Project name", { exact: true }).fill("Coastal cities");
    await page.getByRole("dialog").getByRole("button", { name: "Create project", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Create your first design" })).toBeVisible();
    await checkLayout();
    await page.screenshot({ path: info.outputPath("empty-project.png"), style: "nextjs-portal { display: none; }" });
    await page.getByRole("main").getByRole("button", { name: "Create design", exact: true }).click();
    await page.getByLabel("Design name", { exact: true }).fill("Coastal city infographic");
    await page.getByRole("dialog").getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Coastal city infographic", level: 1 })).toBeVisible();
    if (width === 390) {
      await page.getByRole("button", { name: "Open designs" }).click();
      await expect(page.getByRole("dialog").getByRole("button", { name: "Coastal city infographic", exact: true })).toHaveAttribute("aria-current", "page");
      await page.keyboard.press("Escape");
    }
    await checkLayout();
    await expect(page.getByRole("button", { name: theme === "dark" ? "Switch to light mode" : "Switch to dark mode" })).toBeVisible();
    await page.getByLabel("What would you like to create?").fill("A coastal city map with cycle paths and a short title");
    await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
    const version = (number: number) => page.getByRole("button", { name: `Version ${number}`, exact: true });
    await expect(version(1)).toHaveAttribute("aria-pressed", "true");
    const resultHeading = page.getByRole("heading", { name: "Your illustration", exact: true });
    if (width === 390) {
      await page.getByRole("button", { name: "View image result" }).click();
      await expect(resultHeading).toBeFocused();
    }
    await page.getByRole("button", { name: "Edit from this image", exact: true }).click();
    await page.getByLabel("What would you like to change?").fill("Use a warm background");
    await page.getByRole("button", { name: "Edit image", exact: true }).click();
    await page.getByRole("button", { name: "View edited image", exact: true }).click();
    await expect(resultHeading).toBeFocused();
    await expect(version(2)).toHaveAttribute("aria-pressed", "true");
    expect(state.editJob?.sourceVersionId).toBe(state.versions[0].versionId);

    await version(1).click();
    const imageDownload = page.waitForEvent("download");
    await page.getByRole("link", { name: "Download image (PNG)", exact: true }).click();
    expect((await imageDownload).suggestedFilename()).toBe(`infocraft-${state.versions[0].assetId}.png`);
    await expect(page.getByRole("button", { name: "Export layout as PNG" })).toHaveCount(0);
    state.document.elements.unshift(sourceText);
    const emptyFrame = (source as DocumentSpec).elements.find(element => element.kind === "image")!;
    state.document.elements.push({ ...emptyFrame, assetId: null });
    await page.reload();
    await version(2).click();
    await page.getByRole("button", { name: "Apply to document", exact: true }).click();
    await page.getByRole("button", { name: "Apply and save", exact: true }).click();
    await expect(page.getByText("Applied", { exact: true })).toBeVisible();
    expect(state.document.elements).toContainEqual(sourceText);
    expect(state.document.elements).toContainEqual(expect.objectContaining({ assetId: state.versions[1].assetId }));
    await expect(page.getByText("Empty image frames are left blank in the PNG.")).toBeVisible();
    await checkLayout();
    await page.getByRole("region", { name: "Your illustration", exact: true }).screenshot({
      path: info.outputPath("history-and-export.png"), style: "nextjs-portal { display: none; }",
    });

    const layoutDownload = page.waitForEvent("download");
    await page.getByRole("button", { name: "Export layout as PNG" }).click();
    const download = await layoutDownload;
    expect(await download.failure()).toBeNull();
    expect(download.suggestedFilename()).toBe(`${artifactId}-r${state.document.revision}.png`);
    const pngData = await readFile((await download.path())!);
    expect(pngData.subarray(0, 8).toString("hex")).toBe("89504e470d0a1a0a");
    expect(pngData.readUInt32BE(16)).toBe(state.document.canvas.width);
    expect(pngData.readUInt32BE(20)).toBe(state.document.canvas.height);
  });
}

test("studio: pin an older image during generation, reload history, and apply an older version at the current revision", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 390, height: 844 });
  const state = await studioAPI(page);
  state.versioned = true;
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByLabel("What would you like to create?").fill("Three views of the coast");
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  const version = (number: number) => page.getByRole("button", { name: `Version ${number}`, exact: true });
  await expect(version(1)).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "Regenerate 1 image", exact: true }).click();
  await expect(version(2)).toHaveAttribute("aria-pressed", "true");

  const result = Promise.withResolvers<void>();
  state.releaseResult = result.promise;
  await page.getByRole("button", { name: "Regenerate 1 image", exact: true }).click();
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
  await expect(page.getByText("Applied", { exact: true })).toBeVisible();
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
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  const apply = page.getByRole("button", { name: "Apply to document", exact: true });
  await expect(apply).toBeEnabled();
  const downloadEvent = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download image (PNG)", exact: true }).click();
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
  await expect(page.getByText("Applied", { exact: true })).toBeVisible();
  expect(state.commits).toBe(2);
  expect(state.document.elements.some(element => element.kind === "image" && element.assetId === assetId)).toBe(true);
  await page.reload();
  await expect(prompt).toHaveValue("An illustrated coastal town");
  await expect(page.getByText("Applied", { exact: true })).toBeVisible();
  expect(state.submissions).toHaveLength(1);
  expect(state.commits).toBe(2);
  await expect(page.getByTestId("canvas-host-svg")).toHaveCount(0);
});

test("S2: only the explicitly applied image version is marked when jobs share an asset", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  state.versioned = true;
  state.sharedAsset = true;
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const prompt = page.getByLabel("What would you like to create?");
  const generate = page.getByRole("button", { name: "Generate 1 image", exact: true });
  const apply = page.getByRole("button", { name: "Apply to document", exact: true });
  const applied = page.getByText("Applied", { exact: true });
  const version = (n: number) => page.getByRole("button", { name: `Version ${n}`, exact: true });

  await prompt.fill("2025: 120 households and 3 collection points");
  await generate.click();
  await expect(version(1)).toBeVisible();
  const firstJobId = state.job?.jobId;
  await page.reload();
  await expect(apply).toBeEnabled();
  expect(state.submissions).toHaveLength(1);
  expect(state.job?.jobId).toBe(firstJobId);
  expect(state.document.elements.some(el => el.kind === "image" && el.assetId === assetId)).toBe(false);
  await apply.click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(applied).toBeVisible();

  await prompt.fill("2025: 150 households and 3 collection points");
  await page.getByRole("button", { name: "Regenerate 1 image", exact: true }).click();
  await expect(version(2)).toHaveAttribute("aria-pressed", "true");
  expect(state.job?.jobId).not.toBe(firstJobId);
  expect(state.versions[0].assetId).toBe(state.versions[1].assetId);
  await expect(apply).toBeEnabled();
  await expect(applied).toHaveCount(0);
  await version(1).click();
  await expect(applied).toBeVisible();
  await version(2).click();
  await apply.click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(applied).toBeVisible();

  await page.reload();
  await expect(version(2)).toHaveAttribute("aria-pressed", "true");
  await expect(applied).toBeVisible();
  await version(1).click();
  await expect(apply).toBeEnabled();
  expect(state.versionApplies).toEqual(state.versions.map(item => item.versionId));
  expect(state.submissions).toHaveLength(2);
});

test("studio: choosing a new frame after generation keeps the result and allows another request", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await page.getByLabel("What would you like to create?").fill("An illustrated coastal town");
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  const apply = page.getByRole("button", { name: "Apply to document", exact: true });
  await expect(apply).toBeEnabled();
  const target = page.getByLabel("Add illustration to", { exact: true });
  const originalFrame = await target.inputValue();
  const generateAgain = page.getByRole("button", { name: "Regenerate 1 image", exact: true });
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
  await expect(page.getByText("Applied", { exact: true })).toBeVisible();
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
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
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
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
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
    for (const width of [320, 390, 768, 1440, 1920]) {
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
    assetId, assetUrl: `/api/v1/assets/${assetId}`, createdAt: projectFixture.createdAt };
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

test("poster: two renderers share editable copy, a single background job, a saved revision and PNG previews", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "vi", url: baseURL! }]);
  const state = await studioAPI(page);
  state.versioned = true;
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  const download = page.getByRole("link", { name: "Xuất PNG", exact: true });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await button("Sinh nền và chèn chữ").click();
  await expect(download).toBeVisible();
  for (const mode of ["Canvas", "HTML/CSS"]) {
    await button(mode).click();
    await expect(download).toBeVisible();
    const preview = page.getByAltText("Bản xem trước có chữ");
    const url = await preview.getAttribute("src");
    expect(url).toMatch(/^blob:/);
    expect(await download.getAttribute("href")).toBe(url);
    const downloaded = page.waitForEvent("download");
    await download.click();
    const file = await downloaded;
    await file.saveAs(info.outputPath(file.suggestedFilename()));
    const bytes = await readFile(await file.path());
    expect([bytes.readUInt32BE(16), bytes.readUInt32BE(20)]).toEqual([1080, 1350]);
  }
  await button("Mẫu Giấy cũ thành giấy mới").click();
  await expect(download).toBeVisible();
  await button("Mẫu Hai cách pha cà phê").click();
  await expect(download).toBeVisible();
  expect(state.submissions).toHaveLength(0);
  await page.getByLabel("Tiêu đề poster").fill("Cà phê Việt");
  await button("Canvas").click();
  await expect(button("Cà phê Việt")).toBeVisible();
  await button("Tạo nền không chữ").click();
  await expect.poll(() => state.submissions.length).toBe(1);
  expect(state.submissions[0]).toMatchObject({ size: "768x1024", prompt: expect.stringContaining("Cà phê Việt") });
  await expect(page.getByLabel("Nền đang dùng")).toHaveValue(/33333333-/);
  await button("HTML/CSS").click();
  await button("Pha phin").click();
  await page.getByLabel("Chữ đang chọn").fill("Phin Việt");
  await button("Lưu vào thiết kế").click();
  await button("Lưu phiên bản").click();
  await expect(button("Đã lưu")).toBeVisible();
  expect(state.document.elements[0]).toMatchObject({ kind: "image", assetId: state.job?.resultAssetId });
  expect(state.document.elements.some(el => el.kind === "text" && el.text === "Phin Việt")).toBe(true);
  await page.reload();
  await expect(page.getByLabel("Đề mục 1")).toHaveValue("Phin Việt");
  await expect(page.getByLabel("Tiêu đề poster")).toHaveValue("Cà phê Việt");
  await page.setViewportSize({ width: 390, height: 820 });
  await expect(download).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByLabel("Chú thích 1").fill("Nội dung quá dài ".repeat(8));
  await page.getByLabel("Cỡ chữ", { exact: true }).fill("500");
  await expect(page.getByText(/Chữ tràn khung/)).toBeVisible();
  await expect(download).toHaveCount(0);
  expect(state.submissions).toHaveLength(1);
});

test("poster: a lost submission can be retried after reload without replacing the full-image draft", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  let first: unknown;
  await page.route("**/images/generate", route => {
    first = route.request().postDataJSON();
    return route.abort("failed");
  }, { times: 1 });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await button("Background with editable text").click();
  await page.getByLabel("Poster title").fill("Vườn xanh");
  await button("Generate text-free background").click();
  await expect(button("Retry same request")).toBeEnabled();
  await page.reload();
  await expect(page.getByLabel("Poster title")).toHaveValue("Vườn xanh");
  await expect(page.locator("#generation-prompt")).toHaveValue("");
  await button("Retry same request").click();
  await expect(page.getByRole("combobox", { name: "Background", exact: true })).toHaveValue(assetId);
  expect(state.submissions).toEqual([first]);
  expect(state.commits).toBe(1);
});

test("poster: validate AI plans before generating and retain edits on revision conflict", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  let valid = false;
  await page.route("**/images/plan-poster", route => {
    expect(route.request().postDataJSON()).toEqual({ source: "Thử chia nội dung" });
    return route.fulfill({ json: { title: "Tái chế", tone: "light", style: "Watercolor", structure: "sequence",
      sections: valid ? [{ heading: "Thu gom", body: "Thu gom giấy." }, { heading: "Phân loại", body: "Tách tạp chất." }] : [] } });
  });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await button("Background with editable text").click();
  await page.getByLabel("Source material").fill("Thử chia nội dung");
  await button("Plan with Gemini").click();
  await expect(page.getByText(/Planning failed/)).toBeVisible();
  await expect(page.getByLabel("Poster title")).toHaveValue("Góc vườn ban mai");
  valid = true;
  await button("Plan with Gemini").click();
  await expect(page.getByLabel("Poster title")).toHaveValue("Tái chế");
  await button("Generate text-free background").click();
  await expect(page.getByRole("combobox", { name: "Background", exact: true })).toHaveValue(assetId);
  await expect.poll(() => state.commits).toBe(1);
  state.applyStatus = 409;
  await page.getByLabel("Heading 1").fill("Thu gom lại");
  await button("Refit text").click();
  await button("Save design").click();
  await button("Save revision").click();
  await expect(page.getByRole("dialog").getByText(/design changed elsewhere/)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByLabel("Heading 1")).toHaveValue("Thu gom lại");
  expect(state.commits).toBe(1);
  expect(state.submissions).toHaveLength(1);
});

test("poster: reuse Studio layouts, suggestions and the saved planning direction in both renderers", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  const label = (id: string) => ({ id, en: id, vi: id, instruction: "fixture" });
  const layouts = [label("bento-grid"), { ...label("binary-comparison"), variants: [label("before-after")] },
    { ...label("linear-progression"), variants: [label("process")] }];
  const styles = [
    { id: "origami", vi: "Gấp giấy", en: "Origami", group: 1, recommendedLayout: "binary-comparison" },
    { id: "chalkboard", vi: "Bảng phấn", en: "Chalkboard", group: 2, recommendedLayout: "linear-progression" },
    { id: "bold-graphic", vi: "Pop art", en: "Bold graphic", group: 5, recommendedLayout: "bento-grid" },
  ];
  await page.route("**/capabilities", route => route.fulfill({ json: {
    providerMode: "mock", imageGeneration: { available: true, providerMode: "mock", layouts, styles },
  } }));
  const refs = { projectId, artifactId, analysisId: "analysis", briefId: "brief" };
  await page.route("**/planning/workspace", route => route.fulfill({ json: {
    workspace: { ...refs, version: 1, directionSetId: "set", directionId: "chosen" },
  } }));
  await page.route("**/planning/direction-sets/set", route => route.fulfill({ json: {
    directionSet: { ...refs, id: "set", options: [
      { id: "chosen", format: "process", layoutId: "linear-progression", style: "friendly", palette: "blue" },
    ] },
  } }));
  await page.route("**/images/suggest-designs", route => route.fulfill({ json: {
    analysisId: "66666666-6666-4666-8666-666666666666", recommendations: [
      { layoutId: "binary-comparison", variantId: "before-after", styleId: "origami", reason: "Show the contrast" },
      { layoutId: "linear-progression", variantId: "process", styleId: "chalkboard", reason: "Explain each step" },
      { layoutId: "bento-grid", styleId: "bold-graphic", reason: "Group related plants" },
    ],
  } }));
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  const field = (name: string) => page.getByRole("combobox", { name, exact: true });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  const original = "A garden in the morning";
  await page.locator("#generation-prompt").fill(original);
  await field("Infographic layout").selectOption("bento-grid");
  const saved = page.waitForResponse(r => r.request().method() === "PATCH" && r.request().postDataJSON().styleId === "bold-graphic");
  await button("Bold graphic").click();
  await saved;
  await button("Background with editable text").click();
  await expect(field("Infographic layout")).toHaveValue("bento-grid");
  await expect(button("Bold graphic")).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("link", { name: "Export PNG" })).toBeVisible();
  await button("Suggest designs").click();
  await page.getByRole("button", { name: /Show the contrast/ }).click();
  await expect(field("Layout variant")).toHaveValue("before-after");
  await expect(button("Origami")).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByLabel("Heading 3")).toHaveValue("Hương vườn");
  await expect(button("Generate text-free background")).toBeDisabled();
  await page.getByRole("button", { name: /Use saved direction/ }).click();
  await expect(field("Layout variant")).toHaveValue("process");
  await expect(field("Typography")).toHaveValue("friendly");
  await expect(button("Origami")).toHaveAttribute("aria-pressed", "true");
  await expect(field("Palette")).toHaveValue("blue");
  await button("HTML/CSS").click();
  await expect(field("Page font")).toHaveValue("Trebuchet MS");
  await button("Generate text-free background").click();
  await expect(field("Background")).toHaveValue(assetId);
  expect(state.submissions).toHaveLength(1);
  expect(state.submissions[0]).toMatchObject({ layoutId: "linear-progression", variantId: "process", styleId: "origami" });
  expect(state.submissions[0]).not.toHaveProperty("locale");
  expect(state.submissions[0]).not.toHaveProperty("analysisId");
  const prompt = String(state.submissions[0].prompt);
  expect(JSON.parse(prompt.split("\n")[1])).toMatchObject({ visualStyle: "friendly", palette: "blue", structure: "sequence", styleId: "origami" });
  expect(prompt).toContain("#5086b6");
  await button("Canvas").click();
  await button("Save design").click();
  await button("Save revision").click();
  await expect(button("Saved")).toBeVisible();
  expect(state.document.theme).toEqual({ fontFamily: "Trebuchet MS", primaryColor: "#5086b6" });
  await page.reload();
  await expect(field("Layout variant")).toHaveValue("process");
  await expect(field("Palette")).toHaveValue("blue");
  await expect(button("Origami")).toHaveAttribute("aria-pressed", "true");
  await button("Full image").click();
  await expect(field("Infographic layout")).toHaveValue("bento-grid");
  await expect(button("Bold graphic")).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("#generation-prompt")).toHaveValue(original);
});

test("poster: compose HTML on demand, protect Canvas, keep edits and save the visible layout", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  const font = page.getByRole("combobox", { name: "Page font" });
  const block = { x: 120, y: 40, width: 840, padding: 18, gap: 14, headingSize: 44, bodySize: 26,
    align: "left", flow: "stack", ink: "#002211", paper: "#fffcef", opacity: 0.9, radius: 20 };
  let calls = 0;
  await page.route("**/images/compose-poster", async route => {
    calls++;
    const body = route.request().postDataJSON();
    expect(body.title).toBe("Góc vườn ban mai");
    expect(Buffer.from(body.preview, "base64").subarray(0, 3).toString("hex")).toBe("ffd8ff");
    expect(body).not.toHaveProperty("source");
    expect(body).not.toHaveProperty("assetId");
    const sections = [330, 665, 1000].map(y => ({ ...block, y, flow: "inline" }));
    if (calls === 2) sections[1].y = sections[0].y;
    return route.fulfill({ json: { font: "Arial", accent: "#334455", title: block, sections } });
  });
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await button("Background with editable text").click();
  await button("Generate text-free background").click();
  await expect(page.getByRole("combobox", { name: "Background", exact: true })).toHaveValue(assetId);
  await expect(font).toHaveValue("Georgia");
  await button("HTML/CSS").click();
  expect(calls).toBe(0);
  await button("Compose with Gemini").click();
  await expect(font).toHaveValue("Arial");
  await page.getByLabel("Heading 1").fill("Nắng đầu ngày");
  await button("Recompose with Gemini").click();
  await expect(page.getByText(/Your previous design is intact/)).toBeVisible();
  await expect(font).toHaveValue("Arial");
  await button("Canvas").click();
  await expect(font).toHaveValue("Georgia");
  await expect(button("Nắng đầu ngày")).toBeVisible();
  await button("HTML/CSS").click();
  await expect(font).toHaveValue("Arial");
  await button("Save design").click();
  await button("Save revision").click();
  await expect(button("Saved")).toBeVisible();
  expect(state.document.theme.fontFamily).toBe("Arial");
  expect(state.document.elements.find(el => el.id === "poster-heading-1")).toMatchObject({
    text: "Nắng đầu ngày", frame: { x: 138, y: 348 },
  });
  await page.reload();
  await expect(font).toHaveValue("Arial");
  await expect(button("Nắng đầu ngày")).toBeVisible();
  expect(calls).toBe(2);
  expect(state.submissions).toHaveLength(1);
});

for (const [width, theme, locale] of [[390, "dark", "vi"], [1440, "light", "en"]] as const) {
  test(`design suggestions stay editable and never generate an image until requested (${locale}, ${width}px)`, async ({ page, context, baseURL }, info) => {
    await context.addCookies([
      { name: "infocraft_locale", value: locale, url: baseURL! },
      { name: "infocraft_theme", value: theme, url: baseURL! },
    ]);
    const vi = locale === "vi";
    const prompt = vi ? "Tái chế giấy qua ba bước: thu gom, nghiền thành bột, ép thành tờ mới."
      : "Three steps to recycle paper: collect it, turn it into pulp, and press new sheets.";
    const analysisId = "66666666-6666-4666-8666-666666666666";
    const requests: unknown[] = [];
    const state = await studioAPI(page);
    await page.setViewportSize({ width, height: 1000 });
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.route("**/api/v1/capabilities", route => route.fulfill({ json: {
      providerMode: "mock", imageGeneration: {
        available: true, providerMode: "mock",
        layouts: [
          { id: "linear-progression", vi: "Quy trình tuần tự", en: "Linear progression", instruction: "Line", variants: [
            { id: "process", vi: "Các bước thực hiện", en: "Process", instruction: "Steps" },
            { id: "timeline", vi: "Dòng thời gian", en: "Timeline", instruction: "Dates" },
          ] },
          { id: "bento-grid", vi: "Lưới thẻ", en: "Bento grid", instruction: "Cards" },
        ],
        styles: [
          { id: "chalkboard", vi: "Bảng phấn", en: "Chalkboard", group: 2, recommendedLayout: "linear-progression" },
          { id: "origami", vi: "Gấp giấy", en: "Origami", group: 1, recommendedLayout: "linear-progression" },
          { id: "bold-graphic", vi: "Pop art", en: "Bold graphic", group: 5, recommendedLayout: "bento-grid" },
        ],
      },
    } }));
    await page.route(`**/api/v1/projects/${projectId}/images/suggest-designs`, route => {
      requests.push(route.request().postDataJSON());
      return route.fulfill({ json: { analysisId, recommendations: [
        { layoutId: "linear-progression", variantId: "process", styleId: "chalkboard",
          reason: vi ? "Đánh số từng bước như một bài học trên bảng." : "Number each step like a lesson on a blackboard." },
        { layoutId: "bento-grid", styleId: "bold-graphic",
          reason: vi ? "Đặt mỗi công đoạn vào một thẻ màu riêng." : "Give each stage a distinct color and card." },
        { layoutId: "linear-progression", variantId: "process", styleId: "origami",
          reason: vi ? "Nếp gấp gợi chất liệu giấy qua từng bước." : "Paper folds echo the material at every step." },
      ] } });
    });

    await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
    const input = page.locator("#generation-prompt");
    const suggest = page.getByRole("button", { name: vi ? "Gợi ý thiết kế" : "Suggest designs" });
    await expect(suggest).toBeDisabled();
    await input.fill(prompt);
    await suggest.click();
    const panel = page.getByRole("region", { name: vi ? "Thiết kế đề xuất" : "Suggested designs" });
    const cards = panel.getByRole("button");
    await expect(cards).toHaveCount(3);
    expect(requests).toEqual([{ prompt, locale }]);
    const layout = page.getByLabel(vi ? "Bố cục infographic" : "Infographic layout", { exact: true });
    const variant = page.getByLabel(vi ? "Biến thể bố cục" : "Layout variant", { exact: true });
    await expect(layout).toHaveValue("");
    await cards.first().click();
    await expect(cards.first()).toHaveAttribute("aria-pressed", "true");
    await expect(layout).toHaveValue("linear-progression");
    await expect(variant).toHaveValue("process");
    await expect(page.getByRole("button", { name: vi ? "Bảng phấn" : "Chalkboard", exact: true })).toHaveAttribute("aria-pressed", "true");
    await expect(input).toHaveValue(prompt);
    await panel.evaluate(element => element.scrollIntoView({ block: "center" }));
    await expect.poll(() => panel.locator("img").evaluateAll(images => images.filter(image =>
      image instanceof HTMLImageElement && image.naturalWidth > 0 && image.getAttribute("src")?.startsWith("/styles/")).length)).toBe(3);
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    await page.screenshot({ path: info.outputPath(`designs-${locale}-${width}.png`), style: "nextjs-portal { display: none; }" });

    await variant.selectOption("timeline");
    await page.getByRole("button", { name: vi ? "Gấp giấy" : "Origami", exact: true }).click();
    await expect(cards.first()).toHaveAttribute("aria-pressed", "false");
    await page.getByRole("button", { name: vi ? "Ẩn gợi ý" : "Hide suggestions" }).click();
    expect(state.submissions).toHaveLength(0);
    expect(state.writeAttempts).toBe(0);
    await page.getByRole("button", { name: vi ? "Tạo 1 ảnh" : "Generate 1 image", exact: true }).click();
    await expect.poll(() => state.submissions.length).toBe(1);
    expect(state.submissions[0]).not.toHaveProperty("analysisId");
    expect(state.submissions[0]).toMatchObject({ prompt, locale, layoutId: "linear-progression", variantId: "timeline", styleId: "origami" });
    expect(requests).toHaveLength(1);
  });
}

test("poster: Canvas freeform layers, history, locking and version survive reload", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await studioAPI(page);
  state.versioned = true;
  const button = (name: string) => page.getByRole("button", { name, exact: true });
  const selected = page.getByRole("textbox", { name: "Selected text", exact: true });
  const save = async () => {
    await button("Save design").click();
    await button("Save revision").click();
    await expect(button("Saved")).toBeVisible();
  };
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}`);
  await button("Background with editable text").click();
  await button("Generate text-free background").click();
  await expect(page.getByRole("combobox", { name: "Background", exact: true })).toHaveValue(/33333333-/);
  await button("Keep background only").click();
  await expect(button("Góc vườn ban mai")).toHaveCount(0);
  await button("Undo").click();
  await expect(button("Góc vườn ban mai")).toBeVisible();
  await button("Redo").click();
  await button("Add text").click();
  await selected.fill("Custom heading");
  await page.getByLabel("Rotation (°)").fill("15");
  await page.getByLabel("Opacity (%)").fill("75");
  await button("Custom heading").click();
  await button("Duplicate layer").click();
  await selected.fill("Second label");
  await button("Second label").click();
  await button("Send layer backward").click();
  await button("Delete layer").click();
  await expect(button("Second label")).toHaveCount(0);
  await button("Undo").click();
  await expect(button("Second label")).toBeVisible();
  await page.getByRole("combobox", { name: "Text layer", exact: true }).selectOption("poster-custom-1");
  await button("Lock selected layer").click();
  await expect(selected).toBeDisabled();
  await save();
  expect(state.document.elements[0]).toMatchObject({ imageVersionId: state.job?.versionId, assetId: state.job?.resultAssetId });
  expect(state.document.elements[1]).toMatchObject({ text: "Second label" });
  expect(state.document.elements[2]).toMatchObject({ text: "Custom heading", frame: { rotation: 15, opacity: 0.75 }, locks: { content: true } });
  await page.reload();
  await page.getByRole("combobox", { name: "Text layer", exact: true }).selectOption("poster-custom-1");
  await button("Unlock selected layer").click();
  await expect(selected).toBeDisabled();
  await save();
  await expect(selected).toBeEnabled();
  await selected.fill("Updated");
  await save();
  expect(state.document.elements[2]).toMatchObject({ text: "Updated" });
  expect(state.submissions).toHaveLength(1);
});
