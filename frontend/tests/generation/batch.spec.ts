import { expect, test, type Page } from "../fixtures";
import { planningCapabilities } from "./planning-capabilities";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const sourceId = "33333333-3333-4333-8333-333333333333";
const briefId = "44444444-4444-4444-8444-444444444444";
const analysisId = "55555555-5555-4555-8555-555555555555";
const setId = "66666666-6666-4666-8666-666666666666";
const outlineId = "77777777-7777-4777-8777-777777777777";
const batchId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const outputs = ["bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2"];
const assets = ["cccccccc-cccc-4ccc-8ccc-ccccccccccc1", "cccccccc-cccc-4ccc-8ccc-ccccccccccc2"];
const createdAt = "2026-11-13T00:00:00Z";
const routePath = `/projects/${projectId}/artifacts/${artifactId}?mode=analysis`;
const projectPath = `/api/v1/projects/${projectId}`;
const planningPath = `${projectPath}/artifacts/${artifactId}/planning`;
const text = "Sort waste at home.";
// A 1×1 PNG served by the authorized asset route.
const pixel = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=", "base64");

type PageState = Record<string, unknown> & { pageId: string; state: string };
type Batch = Record<string, unknown> & { status: string; pages: PageState[] };

const pageIds = ["_page-1", "-page-2"];
function batchPage(index: number, values: Record<string, unknown> = {}): PageState {
  return {
    pageId: pageIds[index], index, title: ["Sort waste at home", "Bring waste to the collection point with a very long descriptive title"][index],
    outputArtifactId: outputs[index], targetId: "page-image", baseRevision: 2, prompt: "prompt", promptHash: "0".repeat(64),
    attempt: 0, maxAttempts: 3, idempotencyKey: null, imageJobId: null, assetId: null, state: "pending", error: null,
    application: "none", appliedRevision: null, ...values,
  };
}
function batchOf(status: string, pages: PageState[], providerMode = "mock"): Batch {
  return {
    id: batchId, projectId, artifactId, approvedOutlineId: outlineId, contentHash: "hash-1", baseWorkspaceVersion: 6,
    compilerVersion: "s4-r1", providerMode, status, idempotencyKey: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", createdAt, updatedAt: createdAt, pages,
  };
}
const ready = (index: number, values: Record<string, unknown> = {}) => batchPage(index, { state: "succeeded", attempt: 1, assetId: assets[index], ...values });

async function batchFixture(page: Page, initial: Batch | null, providerMode = "mock", outlineStatus: "approved" | "draft" = "approved", byokProviders?: string[]) {
  const scope = { projectId, artifactId, createdAt };
  const revisions = [2, 2];
  const state = { batch: initial, posts: [] as { path: string; body: Record<string, unknown> }[], unhandled: [] as string[] };
  const workspace = {
    projectId, artifactId, version: 6, sourceId, briefId, analysisId, directionSetId: setId, directionId: "list",
    outlineId, approvedOutlineId: outlineStatus === "approved" ? outlineId : null,
  };
  const evidence = { sourceId, start: 0, end: text.length, quote: text };
  const json: Record<string, unknown> = {
    "/workspace": { workspace, articlePlanning: { enabled: true, schemaVersion: 1 }, generationBatch: { enabled: true, providerMode, byokProviders, styles: byokProviders ? [{ id: "chalkboard", vi: "Bảng phấn", en: "Chalkboard", group: 2, recommendedLayout: "linear-progression" }] : undefined, maxPages: 5, compilerVersion: "s4-r1" } },
    [`/sources/${sourceId}`]: { source: { ...scope, id: sourceId, title: "Recycling", text } },
    [`/briefs/${briefId}`]: { brief: { ...scope, id: briefId, goal: "guide", audience: "General readers", detail: "standard", contentLanguage: "vi", desiredPageCount: "auto", mustKeepNotes: [] } },
    [`/analyses/${analysisId}`]: { analysis: {
      ...scope, id: analysisId, sourceId, briefId, topic: "Recycling", mainMessage: "Recycle at home", ambiguities: [], unmetMustKeepNotes: [],
      units: [{ id: "u0", kind: "instruction", text, priority: "required", evidence: [evidence], facts: [] }],
      provider: { mode: "mock", model: "scripted", promptVersion: "test", calls: 1, inputTokens: null, outputTokens: null },
    } },
    "/jobs": { items: [] },
    [`/direction-sets/${setId}`]: { directionSet: {
      ...scope, id: setId, analysisId, briefId, catalogVersion: "s4-r1", unavailable: [],
      options: [{ id: "list", format: "list", style: "friendly", palette: "green", reason: "One point reads as a list.", supportingUnitIds: ["u0"] }],
    } },
    [`/outlines/${outlineId}`]: { outline: {
      ...scope, id: outlineId, status: outlineStatus, contentHash: "hash-1", sourceId, briefId, analysisId,
      directionSetId: setId, directionId: "list", style: "friendly", palette: "green",
      pages: [
        { id: pageIds[0], title: "Sort", sections: [{ id: "s1", heading: "Sort waste", text, unitIds: ["u0"], preservedFactIds: [], origin: "source" }] },
        { id: pageIds[1], title: "Bring", sections: [{ id: "s2", heading: "Bring waste", text: "Bring waste to the collection point.", unitIds: [], preservedFactIds: [], origin: "user" }] },
      ],
      requiredUnitIds: ["u0"], omittedUnits: [], repetitions: [], acknowledgments: ["custom_content"],
    }, issues: [] },
  };
  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const method = request.method();
    if (method === "GET" && path === "/api/v1/capabilities") return route.fulfill({ json: planningCapabilities });
    if (byokProviders && method === "GET" && path === "/api/v1/me/image-credentials") {
      return route.fulfill({ json: { credentials: [{ provider: "openai", id: "project-key", label: "Research", status: "active" }] } });
    }
    if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: projectId, displayName: "Alex", email: "alex@example.com" } } });
    if (path === projectPath) return route.fulfill({ json: { project: { id: projectId, name: "Recycling", createdAt, updatedAt: createdAt } } });
    if (path === `${projectPath}/artifacts`) return route.fulfill({ json: { items: [{ id: artifactId, projectId, name: "Article", prompt: "", revision: 1, updatedAt: createdAt }] } });
    const target = outputs.findIndex(id => path === `${projectPath}/artifacts/${id}`);
    if (target >= 0 && method === "GET") return route.fulfill({ json: { artifact: { id: outputs[target], revision: revisions[target] }, document: {} } });
    if (assets.some(id => path === `/api/v1/assets/${id}`)) return route.fulfill({ contentType: "image/png", body: pixel });
    const suffix = path.startsWith(planningPath) ? path.slice(planningPath.length) : "";
    if (method === "GET" && suffix in json) return route.fulfill({ json: json[suffix] });
    if (method === "GET" && suffix === "/generation-batches") return route.fulfill({ json: { items: state.batch ? [state.batch] : [] } });
    if (method === "GET" && suffix === `/generation-batches/${batchId}`) return route.fulfill({ json: { batch: state.batch } });
    if (method === "POST" && suffix.startsWith("/generation-batches")) {
      const body = request.postDataJSON();
      state.posts.push({ path: suffix, body });
      if (suffix === "/generation-batches") {
        expect(body).toMatchObject({ approvedOutlineId: outlineId, contentHash: "hash-1", baseWorkspaceVersion: 6 });
        state.batch = {
          ...batchOf("running", [batchPage(0, { state: "generating", attempt: 1 }), batchPage(1)], body.imageBilling ? "real" : providerMode),
          idempotencyKey: body.idempotencyKey, styleId: body.styleId, imageBilling: body.imageBilling,
        };
        return route.fulfill({ status: 202, json: { batch: state.batch } });
      }
      const index = state.batch?.pages.findIndex(item => suffix === `/generation-batches/${batchId}/pages/${item.pageId}/apply`) ?? -1;
      if (index >= 0) {
        expect(body).toMatchObject({ baseRevision: revisions[index] });
        revisions[index]++;
        state.batch = { ...state.batch!, pages: state.batch!.pages.map((item, i) => i === index ? { ...item, application: "applied", appliedRevision: revisions[index] } : item) };
        return route.fulfill({ json: { batch: state.batch, document: {} } });
      }
      if (suffix === `/generation-batches/${batchId}/controls` && body.action === "retry_page") {
        state.batch = { ...state.batch!, status: "running", pages: state.batch!.pages.map(item => item.pageId === body.pageId ? { ...item, state: "pending", error: null } : item) };
        return route.fulfill({ json: { batch: state.batch } });
      }
      if (suffix === `/generation-batches/${batchId}/controls` && body.action === "abandon") {
        state.batch = { ...state.batch!, status: "abandoned", pages: state.batch!.pages.map(item => item.state === "pending" ? { ...item, state: "cancelled" } : item) };
        return route.fulfill({ json: { batch: state.batch } });
      }
    }
    state.unhandled.push(`${method} ${path}`);
    return route.abort("failed");
  });
  return state;
}

test("mobile outline review keeps actions visible and returns keyboard focus", async ({ page, context, baseURL }) => {
  await context.addCookies([
    { name: "infocraft_locale", value: "en", url: baseURL! },
    { name: "infocraft_theme", value: "dark", url: baseURL! },
  ]);
  await page.setViewportSize({ width: 390, height: 570 });
  const state = await batchFixture(page, null, "mock", "draft");
  await page.goto(routePath);
  const trigger = page.getByRole("button", { name: "Approve outline", exact: true });
  await expect(trigger).toBeVisible();
  await expect(page.getByRole("button", { name: "Generate 2 images" })).toHaveCount(0);
  await trigger.click();
  const dialog = page.getByRole("dialog", { name: "Review before approval" });
  const confirm = dialog.getByRole("button", { name: "Confirm approval" });
  await expect(confirm).toBeInViewport();
  await expect(confirm).toBeDisabled();
  await dialog.getByRole("checkbox").check();
  await expect(confirm).toBeEnabled();
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(trigger).toBeFocused();
  expect(state.posts).toEqual([]);
  await trigger.press("Enter");
  await expect(confirm).toBeDisabled();
});

test("batch bootstrap retry returns keyboard focus to the heading", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await batchFixture(page, null);
  // Development builds can mount twice. Keep bootstrap unavailable until the user retries.
  let unavailable = true;
  await page.route(url => url.pathname === `${planningPath}/generation-batches` && url.searchParams.has("limit"), route => {
    if (unavailable) {
      return route.fulfill({ status: 503, json: { error: { code: "planning_unavailable", message: "Unavailable" } } });
    }
    return route.fallback();
  });
  await page.goto(routePath);
  const panel = page.locator('section[aria-labelledby="batch-heading"]');
  const retry = panel.getByRole("button", { name: "Retry loading" });
  await retry.focus();
  unavailable = false;
  await page.keyboard.press("Enter");
  await expect(panel.getByRole("heading", { level: 3 })).toBeFocused();
  await expect(panel.getByRole("button", { name: "Generate 2 images" })).toBeEnabled();
});

test("an approved outline is generated after confirmation, restored on reload and saved per image", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await batchFixture(page, null);
  await page.goto(routePath);
  const panel = page.locator('section[aria-labelledby="batch-heading"]');
  await expect(panel.getByText("The approved outline has 2 pages.")).toBeVisible();
  await expect(panel.getByText("Mock mode", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "Generate 2 images" }).click();
  const sheet = page.getByRole("dialog", { name: "Generate 2 images from the approved outline?" });
  await expect(sheet.getByText("2 new designs will be created in this project, each holding one image.")).toBeVisible();
  await expect(sheet.getByText("Mock mode: images are samples and nothing is charged.")).toBeVisible();
  await expect(sheet.getByText(/Each page is one raster image/)).toBeVisible();
  expect(state.posts).toHaveLength(0);
  await sheet.getByRole("button", { name: "Generate 2 images" }).click();
  await expect(panel.getByText("0 of 2 images generated")).toBeVisible();
  await expect(panel.getByText("Generating image", { exact: true })).toBeVisible();
  expect(state.posts).toHaveLength(1);

  await page.reload();
  await expect(panel.getByText("Generating image", { exact: true })).toBeVisible();
  // The server finishes the run; the page only reads the batch.
  state.batch = batchOf("completed", [ready(0), ready(1)]);
  await expect(panel.getByText("2 of 2 images generated")).toBeVisible();
  await expect(panel.getByRole("img")).toHaveCount(2);
  await page.reload();
  await expect(panel.getByText("2 of 2 images generated")).toBeVisible();
  await expect(panel.getByRole("link", { name: "Open design" }).first()).toHaveAttribute("href", `/projects/${projectId}/artifacts/${outputs[0]}`);
  expect(state.posts).toHaveLength(1);

  await panel.getByRole("button", { name: "Save image to design" }).first().click();
  const confirm = page.getByRole("dialog", { name: "Save image to design?" });
  await expect(confirm).toContainText("Sort waste at home");
  expect(state.posts).toHaveLength(1);
  await confirm.getByRole("button", { name: "Save image" }).click();
  await expect(panel.getByText("Saved to design")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Save image to design" })).toHaveCount(1);
  await panel.getByRole("button", { name: "Save image to design" }).click();
  await expect(confirm).toContainText("Bring waste");
  await confirm.getByRole("button", { name: "Save image" }).click();
  await expect(panel.getByText("Saved to design")).toHaveCount(2);
  expect(state.posts.map(post => post.path)).toEqual([
    "/generation-batches",
    `/generation-batches/${batchId}/pages/_page-1/apply`,
    `/generation-batches/${batchId}/pages/-page-2/apply`,
  ]);
  expect(state.unhandled).toEqual([]);
});

test("mobile dark: a failed page is retried and an unknown outcome is ended from the keyboard without overflow", async ({ page, context, baseURL }) => {
  await context.addCookies([
    { name: "infocraft_locale", value: "vi", url: baseURL! },
    { name: "infocraft_theme", value: "dark", url: baseURL! },
  ]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  const failed = batchPage(1, { state: "failed", attempt: 1, error: { code: "provider_timeout", message: "failed", retryable: true } });
  const state = await batchFixture(page, batchOf("needs_attention", [ready(0), failed], "real"), "real");
  await page.goto(routePath);
  const panel = page.locator('section[aria-labelledby="batch-heading"]');
  await expect(panel.getByText("Đã tạo 1/2 ảnh")).toBeVisible();
  await expect(panel.getByText("Nhà cung cấp thật", { exact: true })).toBeVisible();
  await expect(panel.getByText("Nhà cung cấp không phản hồi kịp. Bạn có thể thử lại.")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.setViewportSize({ width: 320, height: 844 });
  const firstPage = panel.getByRole("listitem").filter({ has: page.getByRole("button", { name: "Lưu ảnh vào thiết kế" }) });
  const cardBounds = await firstPage.boundingBox();
  const actionBounds = await firstPage.getByRole("button", { name: "Lưu ảnh vào thiết kế" }).boundingBox();
  expect(actionBounds!.x + actionBounds!.width).toBeLessThanOrEqual(cardBounds!.x + cardBounds!.width);
  await page.setViewportSize({ width: 390, height: 844 });

  const retry = panel.getByRole("button", { name: "Thử lại trang này" });
  await expect(retry).toHaveCount(1);
  await retry.focus();
  await page.keyboard.press("Enter");
  await expect(panel.getByText("Đang tạo", { exact: true })).toBeVisible();
  expect(state.posts.at(-1)).toMatchObject({ body: { action: "retry_page", pageId: "-page-2" } });

  // The provider outcome of the retried page becomes unknown.
  const unknown = batchPage(1, { state: "unknown", attempt: 2, error: { code: "provider_outcome_unknown", message: "unknown", retryable: false } });
  state.batch = batchOf("needs_attention", [ready(0), unknown], "real");
  await expect(panel.getByText("Chưa rõ kết quả")).toBeVisible();
  await expect(panel.getByRole("button", { name: "Thử lại trang này" })).toHaveCount(0);
  await expect(panel.getByRole("button", { name: "Tiếp tục" })).toHaveCount(0);
  const posts = state.posts.length;

  const end = panel.getByRole("button", { name: "Kết thúc lần tạo này" });
  await end.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Kết thúc lần tạo này?" });
  await expect(dialog).toContainText("vẫn có thể hoàn tất và phát sinh phí");
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(end).toBeFocused();
  expect(state.posts).toHaveLength(posts);
  await page.keyboard.press("Enter");
  await dialog.getByRole("button", { name: "Kết thúc", exact: true }).click();
  await expect(panel.getByText("Đã kết thúc", { exact: true })).toBeVisible();
  expect(state.posts.at(-1)).toMatchObject({ body: { action: "abandon", pageId: null } });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(state.unhandled).toEqual([]);
});

test("Batch BYOK: personal-only confirmation and same-request recovery after a lost response", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await page.setViewportSize({ width: 390, height: 844 });
  const state = await batchFixture(page, null, "unavailable", "approved", ["openai"]);
  let first: Record<string, unknown> | undefined;
  await page.route(url => url.pathname === planningPath + "/generation-batches", route => {
    if (route.request().method() !== "POST" || first) return route.fallback();
    first = route.request().postDataJSON();
    return route.abort("failed");
  });
  await page.goto(routePath);
  const panel = page.locator('section[aria-labelledby="batch-heading"]');
  await panel.getByRole("button", { name: "Generate 2 images" }).click();
  const dialog = page.getByRole("dialog", { name: "Generate 2 images from the approved outline?" });
  const confirm = dialog.getByRole("button", { name: "Generate 2 images" });
  await expect(confirm).toBeDisabled();
  await dialog.getByRole("button", { name: "View all (1)" }).click();
  const gallery = page.getByRole("dialog", { name: "Style gallery" });
  await gallery.getByRole("button", { name: "Chalkboard" }).click();
  await gallery.getByRole("button", { name: "Apply" }).click();
  await expect(confirm).toBeDisabled();
  await expect(dialog.getByText(/Live provider: each image may be charged/)).toBeVisible();
  await expect(dialog.getByRole("combobox", { name: "Billing source" }).locator("option")).toHaveText(["OpenAI API"]);
  await dialog.getByRole("combobox", { name: "Personal API key" }).selectOption({ label: "Research" });
  await expect(dialog.getByText(/Uses “Research”/)).toBeVisible();
  await expect(confirm).toBeEnabled();
  expect(await dialog.evaluate(element => element.scrollWidth <= element.clientWidth)).toBe(true);
  await page.screenshot({ path: info.outputPath("batch-byok-confirm-390.png") });
  await confirm.click();
  await expect(dialog.getByRole("alert")).toContainText("not confirmed");
  expect(first?.styleId).toBe("chalkboard");
  expect(first?.imageBilling).toEqual({ source: "user", provider: "openai", credentialId: "project-key" });
  await page.reload();
  await expect(panel.getByText("Billing source: Personal key · OpenAI API")).toBeVisible();
  await panel.getByRole("button", { name: "Retry the generation request" }).click();
  await expect(panel.getByText("0 of 2 images generated")).toBeVisible();
  expect(state.posts.map(post => post.body)).toEqual([first]);
  await page.reload();
  await expect(panel.getByText("Billing source: Personal key · OpenAI API")).toBeVisible();
  await expect(panel.getByRole("combobox")).toHaveCount(0);
  await expect(panel.getByText("Mock mode", { exact: true })).toHaveCount(0);
  await panel.screenshot({ path: info.outputPath("batch-byok-reloaded-390.png") });
  expect(state.unhandled).toEqual([]);
});
