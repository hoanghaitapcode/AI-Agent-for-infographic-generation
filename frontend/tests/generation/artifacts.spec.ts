import { expect, test, type Page } from "../fixtures";
import source from "../../../docs/contracts/fixtures/document-example.json";

const projectId = "11111111-1111-4111-8111-111111111111";
const firstId = "44444444-4444-4444-8444-444444444444";
const secondId = "55555555-5555-4555-8555-555555555555";
const assetId = "33333333-3333-4333-8333-333333333333";
const project = { id: projectId, name: "Visual stories", createdAt: "2026-10-18T00:00:00Z", updatedAt: "2026-10-18T00:00:00Z" };
type Spec = typeof source;
type Metadata = { id: string; projectId: string; name: string; prompt: string; revision: number; createdAt: string; updatedAt: string };

async function workspaceAPI(page: Page) {
  const items: Metadata[] = [{ ...project, id: firstId, projectId, name: "First artifact", prompt: "", revision: 1 }];
  const docs = new Map<string, Spec>([[firstId, { ...structuredClone(source), documentId: firstId, elements: [] }]]);
  const jobs = new Map<string, Record<string, unknown>>();
  const generationRequests: Record<string, unknown>[] = [];
  const documentRequests: string[] = [];
  await page.route("**/api/v1/**", async route => {
    const req = route.request(); const path = new URL(req.url()).pathname; const method = req.method();
    if (path.endsWith("/auth/me")) return route.fulfill({ json: { user: { id: projectId, displayName: "Alex", email: "alex@example.com" } } });
    if (path.endsWith("/capabilities")) return route.fulfill({ json: { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
    if (path === "/api/v1/projects") return route.fulfill({ json: { items: [project], limit: 12, offset: 0 } });
    if (path === `/api/v1/projects/${projectId}`) return route.fulfill({ json: { project } });
    if (path === `/api/v1/projects/${projectId}/document`) return route.fulfill({ json: docs.get(firstId) });
    const base = `/api/v1/projects/${projectId}/artifacts`;
    if (path === base) {
      if (method === "GET") return route.fulfill({ json: { items } });
      const artifact = { ...project, projectId, id: secondId, name: req.postDataJSON().name, prompt: "", revision: 1 };
      items.push(artifact); const doc = { ...structuredClone(source), documentId: secondId, elements: [] };
      docs.set(secondId, doc);
      return route.fulfill({ status: 201, json: { artifact, document: doc } });
    }
    if (path.startsWith(`${base}/`)) {
      const [id, ...parts] = path.slice(base.length + 1).split("/"); const endpoint = parts.join("/");
      const artifact = items.find(item => item.id === id);
      if (!artifact) return route.fulfill({ status: 404, json: { error: { code: "not_found" } } });
      if (endpoint === "planning/workspace" && method === "GET") return route.fulfill({ json: {
        workspace: { projectId, artifactId: id, version: 0 }, articlePlanning: { enabled: false, schemaVersion: 1 },
      } });
      if (!endpoint) {
        if (method === "DELETE") { items.splice(items.indexOf(artifact), 1); docs.delete(id); jobs.delete(id); return route.fulfill({ status: 204 }); }
        if (method === "PATCH") Object.assign(artifact, req.postDataJSON());
        return route.fulfill({ json: { artifact, document: docs.get(id) } });
      }
      if (endpoint === "document") {
        documentRequests.push(id);
        if (method === "PUT") { const doc = { ...req.postDataJSON().spec, revision: docs.get(id)!.revision + 1 }; docs.set(id, doc); artifact.revision = doc.revision; }
        return route.fulfill({ json: docs.get(id) });
      }
      if (endpoint === "restore" && method === "POST") {
        const { baseRevision } = req.postDataJSON();
        const doc = { ...docs.get(id)!, revision: baseRevision + 1 };
        docs.set(id, doc);
        artifact.revision = doc.revision;
        return route.fulfill({ json: doc });
      }
      if (endpoint === "versions") {
        return route.fulfill({ json: { items: [{ revision: docs.get(id)!.revision, createdAt: "2026-10-18T00:00:00Z" }], limit: 20, offset: 0 } });
      }
      if (endpoint.startsWith("versions/")) {
        const rev = Number(endpoint.slice("versions/".length));
        return route.fulfill({ json: { ...docs.get(id)!, revision: rev } });
      }
      if (endpoint === "jobs/latest") return route.fulfill({ json: { job: jobs.get(id) ?? null } });
      if (endpoint === "versions") return route.fulfill({ json: { items: [{ revision: docs.get(id)!.revision, createdAt: project.createdAt }], limit: 20, offset: 0 } });
      if (endpoint === "images/generate") {
        const body = req.postDataJSON(); generationRequests.push({ ...body, artifactId: id });
        const job = { ...body, projectId, artifactId: id, jobId: "22222222-2222-4222-8222-222222222222", status: "succeeded", resultAssetId: assetId };
        jobs.set(id, job); return route.fulfill({ status: 202, json: { ...job, status: "queued" } });
      }
    }
    if (path.includes("/jobs/")) return route.fulfill({ json: [...jobs.values()].find(job => path.endsWith(String(job.jobId))) });
    if (path.endsWith(`/assets/${assetId}`)) return route.fulfill({ contentType: "image/png", body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=", "base64") });
    return route.fallback();
  });
  return { items, docs, generationRequests, documentRequests };
}

test("the sidebar stays mounted while creating and switching artifacts", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 1440, height: 900 });
  const state = await workspaceAPI(page);
  state.items[0].name = "123123";
  state.items[0].prompt = "Keep the first artifact independent";
  const projectPath = `/projects/${projectId}`;
  const firstPath = `${projectPath}/artifacts/${firstId}`;
  const secondPath = `${projectPath}/artifacts/${secondId}`;
  const releaseRefresh = Promise.withResolvers<void>();
  let creating = false;
  await page.route(`**/api/v1${projectPath}/artifacts`, async route => {
    if (route.request().method() === "POST") creating = true;
    if (creating && route.request().method() === "GET") await releaseRefresh.promise;
    await route.fallback();
  });

  await page.goto(firstPath);
  const prompt = page.getByLabel("What would you like to create?");
  await expect(prompt).toHaveValue(state.items[0].prompt);
  const firstArtifact = page.getByRole("button", { name: "123123", exact: true });
  const originalRow = await firstArtifact.elementHandle();
  await page.getByRole("button", { name: "Create artifact", exact: true }).click();
  await page.getByLabel("Artifact name", { exact: true }).fill("Hihihih");
  try {
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`${secondPath}$`));
    expect(await originalRow.evaluate(node => node.isConnected)).toBe(true);
    await expect(page.getByRole("button", { name: "Hihihih", exact: true })).toHaveAttribute("aria-current", "page");
    await expect(prompt).toHaveValue("");
  } finally {
    releaseRefresh.resolve();
  }
  await page.goBack();
  await expect(page).toHaveURL(new RegExp(`${firstPath}$`));
  await expect(prompt).toHaveValue(state.items[0].prompt);
  await page.goForward();
  await expect(page).toHaveURL(new RegExp(`${secondPath}$`));
  await expect(prompt).toHaveValue("");
  await firstArtifact.click();
  await expect(prompt).toHaveValue(state.items[0].prompt);
  expect(await originalRow.evaluate(node => node.isConnected)).toBe(true);
});

test("an empty project opens its first artifact after creation", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await workspaceAPI(page);
  state.items.length = 0;
  const projectPath = `/projects/${projectId}`;
  await page.goto(projectPath);
  await page.getByRole("button", { name: "Create artifact", exact: true }).first().click();
  await page.getByLabel("Artifact name", { exact: true }).fill("First artifact");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`${projectPath}/artifacts/${secondId}$`));
  await expect(page.getByRole("button", { name: "First artifact", exact: true })).toHaveAttribute("aria-current", "page");
  await expect(page.getByLabel("What would you like to create?")).toHaveValue("");
});

test("workspace keeps its shell and shared reads across create, rename and delete", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const reads: string[] = [];
  page.on("request", request => { if (request.method() === "GET" && new URL(request.url()).pathname.startsWith("/api/v1/")) reads.push(new URL(request.url()).pathname); });
  const state = await workspaceAPI(page);
  await page.goto(`/projects/${projectId}`);
  await expect(page).toHaveURL(new RegExp(`/artifacts/${firstId}$`));
  await expect(page.getByLabel("What would you like to create?")).toBeVisible();
  const shell = await page.locator("aside").first().elementHandle();
  const sharedReads = () => ({
    projects: reads.filter(path => path === `/api/v1/projects/${projectId}`).length,
    artifacts: reads.filter(path => path === `/api/v1/projects/${projectId}/artifacts`).length,
  });
  expect(sharedReads()).toEqual({ projects: 1, artifacts: 1 });
  await page.getByRole("button", { name: "Create artifact", exact: true }).click();
  await page.getByLabel("Artifact name", { exact: true }).fill("Second artifact");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await expect(page.getByLabel("What would you like to create?")).toHaveValue("");
  expect(await shell!.evaluate(node => node.isConnected)).toBe(true);
  expect(sharedReads()).toEqual({ projects: 1, artifacts: 1 });
  expect(state.documentRequests.filter(id => id === secondId)).toHaveLength(0);
  const planningBefore = reads.filter(path => path.endsWith("/planning/workspace")).length;
  await page.getByRole("button", { name: "Rename Second artifact", exact: true }).click();
  await page.getByLabel("Artifact name", { exact: true }).fill("Renamed artifact");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Renamed artifact", exact: true })).toBeVisible();
  expect(reads.filter(path => path.endsWith("/planning/workspace")).length).toBe(planningBefore);
  await page.goBack();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${firstId}$`));
  await expect(page.getByLabel("What would you like to create?")).toBeVisible();
  await page.goForward();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await expect(page.getByRole("heading", { name: "Renamed artifact", exact: true })).toBeVisible();
  expect(await shell!.evaluate(node => node.isConnected)).toBe(true);
  expect(sharedReads()).toEqual({ projects: 1, artifacts: 1 });
  await page.getByRole("button", { name: "Delete Renamed artifact", exact: true }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${firstId}$`));
  await expect(page.getByLabel("What would you like to create?")).toBeVisible();
  expect(await shell!.evaluate(node => node.isConnected)).toBe(true);
  expect(sharedReads()).toEqual({ projects: 1, artifacts: 1 });
});

test("project workspace manages independent artifacts and restores a generated result after reopening", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 1512, height: 1000 });
  const errors: string[] = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("console", message => { if (/MISSING_MESSAGE|INVALID_MESSAGE|hydrat/i.test(message.text())) errors.push(message.text()); });
  const state = await workspaceAPI(page);
  await page.goto("/projects");
  await page.getByRole("link", { name: "Open project", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/projects/${projectId}/artifacts/${firstId}$`), { timeout: 15000 });
  const prompt = page.getByLabel("What would you like to create?");
  await prompt.fill("Keep the first artifact independent");
  await expect.poll(() => state.items[0].prompt).toBe("Keep the first artifact independent");
  await page.getByRole("button", { name: "Create artifact", exact: true }).click();
  await page.getByLabel("Artifact name", { exact: true }).fill("City illustration");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await expect(prompt).toHaveValue("");
  await prompt.fill("A green city beside the sea");
  await page.getByRole("button", { name: "Generate illustration", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  expect(state.generationRequests[0]).toMatchObject({ artifactId: secondId, prompt: "A green city beside the sea" });
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByRole("button", { name: "Applied", exact: true })).toBeVisible();
  expect(state.docs.get(firstId)!.elements).toHaveLength(0);
  expect(state.docs.get(secondId)!.elements).toHaveLength(1);
  await page.getByRole("button", { name: "First artifact", exact: true }).click();
  await expect(prompt).toHaveValue("Keep the first artifact independent");
  await expect(page.getByRole("img", { name: "Generated illustration", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "City illustration", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await page.reload();
  await expect(prompt).toHaveValue("A green city beside the sea");
  await expect(page.getByRole("button", { name: "Applied", exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath("artifact-workspace-desktop.png"), fullPage: true });
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(page).toHaveURL(/mode=edit/);
  await expect(page.getByText("Saved · version 3", { exact: true })).toBeVisible();
  await expect(page.locator(`image[data-asset-id="${assetId}"]`)).toHaveAttribute("href", `/api/v1/assets/${assetId}`);
  await page.getByRole("button", { name: "Rename City illustration", exact: true }).click();
  await page.getByLabel("Artifact name", { exact: true }).fill("Final illustration");
  await page.getByRole("button", { name: "Save", exact: true }).last().click();
  await expect(page.getByRole("heading", { name: "Final illustration", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Delete Final illustration", exact: true }).click();
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${firstId}$`));
  await expect(prompt).toHaveValue("Keep the first artifact independent");
  expect(state.items).toHaveLength(1);
  expect(state.docs.has(secondId)).toBe(false);
  expect(state.documentRequests).toContain(secondId);
  expect(errors).toEqual([]);
});

test("R10-T05: studio apply invalidates history cached while the editor is unmounted", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await workspaceAPI(page);
  state.docs.set(firstId, { ...structuredClone(source), documentId: firstId });
  await page.goto(`/projects/${projectId}/artifacts/${firstId}?mode=edit`);
  await page.getByRole("tab", { name: /History & Export/ }).click();
  await expect(page.getByText("Version r1", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Generate", exact: true }).click();
  await page.getByLabel("What would you like to create?").fill("A green coastal city");
  await page.getByRole("button", { name: "Generate illustration", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByRole("button", { name: "Applied", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(page.getByText("Saved · version 2", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: /History & Export/ }).click();
  await expect(page.getByText("Version r2", { exact: true })).toBeVisible();
  await expect(page.getByText("Version r1", { exact: true })).toHaveCount(0);
});

for (const locale of ["vi", "en"]) {
  test(`R09-T09: ${locale} real artifact editor generates and applies through its scoped persistence`, async ({ page, context, baseURL }, info) => {
    await context.addCookies([{ name: "infocraft_locale", value: locale, url: baseURL! }]);
    await page.setViewportSize({ width: 1440, height: 1000 });
    const state = await workspaceAPI(page);
    state.docs.set(firstId, { ...structuredClone(source), documentId: firstId });
    const writes: string[] = [];
    const errors: string[] = [];
    page.on("request", request => { if (request.method() === "PUT" && new URL(request.url()).pathname.endsWith("/document")) writes.push(new URL(request.url()).pathname); });
    page.on("pageerror", error => errors.push(error.message));
    page.on("console", message => { if (/MISSING_MESSAGE|INVALID_MESSAGE|hydrat/i.test(message.text())) errors.push(message.text()); });
    await page.goto(`/projects/${projectId}/artifacts/${firstId}?mode=edit`);
    await page.getByRole("tab", { name: locale === "vi" ? /Ảnh minh họa/ : /Illustrations/ }).click();
    const panel = page.getByRole("region", { name: "Image Studio", exact: true });
    await panel.getByRole("textbox").fill("A coastal city");
    await panel.getByRole("button", { name: locale === "vi" ? "Sinh ảnh mới" : "Generate image", exact: true }).click();
    const apply = panel.getByRole("button", { name: locale === "vi" ? /Gắn vào phần tử/ : /Apply to element/ });
    await expect(apply).toBeEnabled();
    await apply.click();
    await expect(page.getByText(locale === "vi" ? "Đã lưu · phiên bản 2" : "Saved · version 2", { exact: true })).toBeVisible();
    await expect(apply).toBeDisabled();
    expect(writes).toEqual([`/api/v1/projects/${projectId}/artifacts/${firstId}/document`]);
    await expect(page.locator(`image[data-asset-id="${assetId}"]`)).toHaveAttribute("href", `/api/v1/assets/${assetId}`);
    await page.screenshot({ path: info.outputPath(`r09-artifact-${locale}.png`), fullPage: true });
    await page.getByRole("tab", { name: locale === "vi" ? /Lịch sử & Xuất/ : /History & Export/ }).click();
    await expect(page.getByText(locale === "vi" ? "Phiên bản r2" : "Version r2", { exact: true })).toBeVisible();
    expect(errors).toEqual([]);
  });
}

test("R09-T04/T08: editor recovers a job-read 503 using GET only and keeps the prompt", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 1440, height: 1000 });
  const state = await workspaceAPI(page);
  state.docs.set(firstId, { ...structuredClone(source), documentId: firstId });
  let reads = 0;
  await page.route("**/api/v1/jobs/*", route => ++reads === 1
    ? route.fulfill({ status: 503, json: { error: { code: "dependency_unavailable", message: "SECRET upstream stack" } } })
    : route.fallback());
  await page.goto(`/projects/${projectId}/artifacts/${firstId}?mode=edit`);
  await page.getByRole("tab", { name: /Illustrations/ }).click();
  const panel = page.getByRole("region", { name: "Image Studio", exact: true });
  await panel.getByRole("textbox").fill("A coastal city");
  await panel.getByRole("button", { name: "Generate image", exact: true }).click();
  await expect(panel.getByRole("status")).toContainText("Unable to read status");
  await expect(panel.getByRole("textbox")).toHaveValue("A coastal city");
  await expect(page.getByText("SECRET upstream stack", { exact: true })).toHaveCount(0);
  await page.screenshot({ path: info.outputPath("r09-status-recovery.png"), fullPage: true });
  await panel.getByRole("button", { name: "Check status", exact: true }).click();
  await expect(panel.getByRole("button", { name: /Apply to element/ })).toBeEnabled();
  expect(reads).toBe(2);
  expect(state.generationRequests).toHaveLength(1);
});

for (const { width, example } of [{ width: 1440, example: "Thành phố xanh" }, { width: 390, example: "Cùng nhau học hỏi" }]) {
  test(`prompt autosave keeps the artifact layout stable at ${width}px`, async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "infocraft_locale", value: "vi", url: baseURL! }]);
    await page.setViewportSize({ width, height: 844 });
    const state = await workspaceAPI(page);
    const artifactPath = `/projects/${projectId}/artifacts/${firstId}`;
    const save = Promise.withResolvers<void>();
    await page.route(`**/api/v1${artifactPath}`, async route => {
      if (route.request().method() === "PATCH") await save.promise;
      await route.fallback();
    });
    await page.goto(artifactPath);
    const suggestion = page.getByRole("button", { name: example, exact: true });
    const prompt = page.getByRole("textbox", { name: "Bạn muốn tạo hình ảnh gì?" });
    const status = page.getByRole("status").filter({ hasText: "Vui lòng chờ thao tác hiện tại hoàn tất." });
    const promptPosition = () => prompt.evaluate(node => ({
      top: node.getBoundingClientRect().top + window.scrollY,
      scrollY: window.scrollY,
    }));
    await expect(suggestion).toBeEnabled();
    await suggestion.scrollIntoViewIfNeeded();
    const before = await promptPosition();

    try {
      await suggestion.click();
      await expect(status).toBeVisible();
      expect(await promptPosition()).toEqual(before);
    } finally {
      save.resolve();
    }
    await expect(status).toBeHidden();
    expect(await promptPosition()).toEqual(before);
    expect(state.items[0].prompt).toBe(await prompt.inputValue());
    expect(state.items[0].prompt).not.toBe("");
  });
}

test("Vietnamese mobile workspace exposes the artifact sidebar without overflow", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "vi", url: baseURL! }]);
  await page.setViewportSize({ width: 390, height: 844 });
  await workspaceAPI(page);
  await page.goto(`/projects/${projectId}`);
  await expect(page.getByLabel("Bạn muốn tạo hình ảnh gì?")).toBeVisible();
  await page.getByRole("button", { name: "Mở danh sách artifact", exact: true }).click();
  await expect(page.getByRole("button", { name: "First artifact", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Tạo artifact", exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath("artifact-sidebar-mobile.png"), fullPage: true });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test("switching artifact tools asks before discarding an unsaved editor draft", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await workspaceAPI(page);
  state.docs.set(firstId, { ...structuredClone(source), documentId: firstId });
  await page.goto(`/projects/${projectId}/artifacts/${firstId}?mode=edit`);
  const text = page.getByLabel("Title", { exact: true });
  await expect(text).toBeVisible();
  const original = await text.inputValue();
  await text.fill("Keep my unsaved title");
  await page.getByRole("button", { name: "Generate", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Discard unsaved changes?", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Stay here", exact: true }).click();
  await expect(text).toHaveValue("Keep my unsaved title");
  await page.getByRole("button", { name: "Generate", exact: true }).click();
  await page.getByRole("button", { name: "Discard and continue", exact: true }).click();
  await expect(page.getByLabel("What would you like to create?")).toBeVisible();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(text).toHaveValue(original);
  expect(state.docs.get(firstId)!.revision).toBe(1);
});
