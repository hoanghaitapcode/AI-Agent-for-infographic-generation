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
    if (path === `/api/v1/projects/${projectId}/preview`) return route.fulfill({ json: { kind: "empty" } });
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
      if (endpoint === "jobs/latest") {
        const kind = new URL(req.url()).searchParams.get("kind");
        return route.fulfill({ json: { job: kind === "edit_image" ? null : jobs.get(id) ?? null } });
      }
      if (endpoint === "image-versions") return route.fulfill({ json: { items: [], nextBefore: null } });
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
  await page.getByRole("button", { name: "Create design", exact: true }).click();
  await page.getByLabel("Design name", { exact: true }).fill("Hihihih");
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
  await page.getByRole("button", { name: "Create design", exact: true }).first().click();
  await page.getByLabel("Design name", { exact: true }).fill("First artifact");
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
  await page.getByRole("button", { name: "Create design", exact: true }).click();
  await page.getByLabel("Design name", { exact: true }).fill("Second artifact");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await expect(page.getByLabel("What would you like to create?")).toHaveValue("");
  expect(await shell!.evaluate(node => node.isConnected)).toBe(true);
  expect(sharedReads()).toEqual({ projects: 1, artifacts: 1 });
  expect(state.documentRequests.filter(id => id === secondId)).toHaveLength(0);
  const planningBefore = reads.filter(path => path.endsWith("/planning/workspace")).length;
  await page.getByRole("button", { name: "Rename Second artifact", exact: true }).click();
  await page.getByLabel("Design name", { exact: true }).fill("Renamed artifact");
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
  await page.getByRole("button", { name: "Create design", exact: true }).click();
  await page.getByLabel("Design name", { exact: true }).fill("City illustration");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await expect(prompt).toHaveValue("");
  await prompt.fill("A green city beside the sea");
  await page.getByRole("button", { name: "Generate 1 image", exact: true }).click();
  await expect(page.getByRole("button", { name: "Apply to document", exact: true })).toBeEnabled();
  expect(state.generationRequests[0]).toMatchObject({ artifactId: secondId, prompt: "A green city beside the sea" });
  await page.getByRole("button", { name: "Apply to document", exact: true }).click();
  await page.getByRole("button", { name: "Apply and save", exact: true }).click();
  await expect(page.getByText("Applied", { exact: true })).toBeVisible();
  expect(state.docs.get(firstId)!.elements).toHaveLength(0);
  expect(state.docs.get(secondId)!.elements).toHaveLength(1);
  await page.getByRole("button", { name: "First artifact", exact: true }).click();
  await expect(prompt).toHaveValue("Keep the first artifact independent");
  await expect(page.getByRole("img", { name: "Generated illustration", exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "City illustration", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await page.reload();
  await expect(prompt).toHaveValue("A green city beside the sea");
  await expect(page.getByText("Applied", { exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath("artifact-workspace-desktop.png"), fullPage: true });
  expect(state.docs.get(secondId)).toMatchObject({ revision: 3, elements: [{ assetId }] });
  await expect(page.getByRole("button", { name: "Edit", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: /editor/i })).toHaveCount(0);
  await page.getByRole("button", { name: "Rename City illustration", exact: true }).click();
  await page.getByLabel("Design name", { exact: true }).fill("Final illustration");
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
    const promptPosition = () => prompt.evaluate(node => ({
      top: node.getBoundingClientRect().top + window.scrollY,
      scrollY: window.scrollY,
    }));
    await expect(suggestion).toBeEnabled();
    await suggestion.scrollIntoViewIfNeeded();
    const before = await promptPosition();

    const pending = page.waitForRequest(request =>
      request.method() === "PATCH" && new URL(request.url()).pathname === "/api/v1" + artifactPath);
    const ack = pending.then(request => request.response());
    try {
      await suggestion.click();
      const request = await pending;
      expect(request.postDataJSON().prompt).toBe(await prompt.inputValue());
      expect(state.items[0].prompt).toBe("");
      await expect(prompt).toBeEditable();
      expect(await promptPosition()).toEqual(before);
    } finally {
      save.resolve();
    }
    expect((await ack)?.ok()).toBe(true);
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
  await page.getByRole("button", { name: "Mở danh sách thiết kế", exact: true }).click();
  await expect(page.getByRole("button", { name: "First artifact", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Tạo thiết kế", exact: true })).toBeVisible();
  await page.screenshot({ path: info.outputPath("artifact-sidebar-mobile.png"), fullPage: true });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});

test("Undo during PATCH restores the acknowledged prompt before Generate", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await workspaceAPI(page);
  state.items[0].prompt = "Garden";
  const path = `/projects/${projectId}/artifacts/${firstId}`;
  const release = Promise.withResolvers<void>();
  const events: string[] = [];
  await page.route(`**/api/v1${path}`, async route => {
    if (route.request().method() === "PATCH") {
      events.push("PATCH " + route.request().postDataJSON().prompt);
      await release.promise;
    }
    await route.fallback();
  });
  page.on("response", response => {
    if (response.request().method() === "PATCH") events.push("ACK " + response.status());
  });
  page.on("request", request => {
    if (request.url().endsWith("/images/generate")) events.push("Generate " + request.postDataJSON().prompt);
  });
  await page.goto(path);
  const input = page.getByLabel("What would you like to create?");
  await expect(input).toHaveValue("Garden");
  try {
    await input.press("End");
    await input.press("s");
    await input.blur();
    await expect.poll(() => events).toEqual(["PATCH Gardens"]);
    await input.press("Control+z");
    await expect(input).toHaveValue("Garden");
    await input.blur();
    await page.getByRole("button", { name: "Generate 1 image", exact: true }).click({ timeout: 5000 });
    expect(events).toEqual(["PATCH Gardens"]);
  } finally {
    release.resolve();
  }
  await expect.poll(() => state.generationRequests.length).toBe(1);
  expect(events).toEqual(["PATCH Gardens", "ACK 200", "PATCH Garden", "ACK 200", "Generate Garden"]);
  expect(state.items[0].prompt).toBe("Garden");
  await expect(input).toHaveValue("Garden");
});

test("Generate retries an unacknowledged prompt after a network failure", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await workspaceAPI(page);
  const path = `/projects/${projectId}/artifacts/${firstId}`;
  const saves: string[] = [];
  await page.route(`**/api/v1${path}`, route => {
    if (route.request().method() === "PATCH") {
      saves.push(route.request().postDataJSON().prompt);
      if (saves.length === 1) return route.abort("failed");
    }
    return route.fallback();
  });
  await page.goto(path);
  const input = page.getByLabel("What would you like to create?");
  await input.fill("Garden");
  await input.blur();
  await expect(page.getByRole("alert").filter({ hasText: "Could not save your prompt draft." })).toBeVisible();
  await expect(input).toHaveValue("Garden");
  expect(state.generationRequests).toEqual([]);
  const generate = page.getByRole("button", { name: "Generate 1 image", exact: true });
  await expect(generate).toBeEnabled();
  await generate.click();
  await expect.poll(() => state.generationRequests.length).toBe(1);
  expect(state.generationRequests[0].prompt).toBe("Garden");
  expect(state.items[0].prompt).toBe("Garden");
  expect(saves).toEqual(["Garden", "Garden"]);
});

test("switching artifacts asks before discarding an unsaved illustration prompt", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await workspaceAPI(page);
  state.items.push({ ...state.items[0], id: secondId, name: "Second artifact" });
  state.docs.set(secondId, { ...structuredClone(source), documentId: secondId, elements: [] });
  const firstPath = `/projects/${projectId}/artifacts/${firstId}`;
  await page.route(`**/api/v1${firstPath}`, route => route.request().method() === "PATCH"
    ? route.fulfill({ status: 503, json: { error: { code: "dependency_unavailable" } } })
    : route.fallback());
  await page.goto(firstPath);
  const prompt = page.getByLabel("What would you like to create?");
  const otherArtifact = page.getByRole("button", { name: "Second artifact", exact: true });
  await prompt.fill("Keep my unsaved prompt");
  await expect(page.getByRole("alert").filter({ hasText: "Could not save your prompt draft." })).toBeVisible();
  await otherArtifact.click();
  await expect(page.getByRole("heading", { name: "Discard unsaved changes?", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Stay here", exact: true }).click();
  await expect(prompt).toHaveValue("Keep my unsaved prompt");
  await otherArtifact.click();
  await page.getByRole("button", { name: "Discard and continue", exact: true }).click();
  await expect(page).toHaveURL(new RegExp(`/artifacts/${secondId}$`));
  await expect(prompt).toHaveValue("");
  expect(state.items[0].prompt).toBe("");
});

for (const { scope, oldPath, destination } of [
  { scope: "artifact", oldPath: `/artifacts/${firstId}?mode=edit`, destination: `/artifacts/${firstId}` },
  { scope: "project", oldPath: "/edit", destination: "/generate" },
]) {
  test(`the old ${scope} edit link opens its image studio`, async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
    await workspaceAPI(page);
    const projectPath = `/projects/${projectId}`;
    await page.goto(projectPath + oldPath);
    await expect(page).toHaveURL(new URL(projectPath + destination, baseURL).href);
    await expect(page.getByLabel("What would you like to create?")).toBeVisible();
    await expect(page.getByRole("button", { name: "Edit", exact: true })).toHaveCount(0);
    await expect(page.getByRole("link", { name: /editor/i })).toHaveCount(0);
    await expect(page.getByTestId("canvas-host-svg")).toHaveCount(0);
  });
}

test("retired editor demos are no longer served", async ({ request }) => {
  for (const path of ["/editor-demo", "/canvas-demo", "/playground"]) {
    expect((await request.get(path)).status()).toBe(404);
  }
});
