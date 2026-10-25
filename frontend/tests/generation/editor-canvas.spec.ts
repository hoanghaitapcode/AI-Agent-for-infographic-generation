import { expect, test, type Page } from "../fixtures";
import source from "../../../docs/contracts/fixtures/document-example.json";
import type { DocumentSpec } from "../../src/features/editor/types";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const secondId = "66666666-6666-4666-8666-666666666666";
const assetId = "55555555-5555-4555-8555-555555555555";
const base = `/api/v1/projects/${projectId}`;
const artifactBase = `${base}/artifacts/${artifactId}`;

async function editorAPI(page: Page) {
  const initial = { ...structuredClone(source as DocumentSpec), documentId: artifactId };
  initial.elements = initial.elements.map(element => element.kind === "image" ? { ...element, assetId } : element);
  const state = { document: initial, snapshot: initial, writes: [] as { baseRevision: number; spec: DocumentSpec }[], saveStatus: 200, restores: 0, imageStatus: 200 };
  const project = { id: projectId, name: "Canvas project", createdAt: "2026-10-25T00:00:00Z", updatedAt: "2026-10-25T00:00:00Z" };
  const artifact = { ...project, id: artifactId, projectId, name: "Canvas artifact", prompt: "", revision: 1 };
  const secondArtifact = { ...artifact, id: secondId, name: "Second canvas" };
  const secondDocument: DocumentSpec = { ...initial, documentId: secondId, elements: initial.elements.map(element => element.kind === "text" ? { ...element, text: "Independent second artifact" } : element) };
  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: projectId, displayName: "Canvas user", email: "canvas@example.com" } } });
    if (path === "/api/v1/projects") return route.fulfill({ json: { items: [project], limit: 12, offset: 0 } });
    if (path === base) return route.fulfill({ json: { project } });
    if (path === `${base}/artifacts`) return route.fulfill({ json: { items: [artifact, secondArtifact] } });
    if (path === `${base}/artifacts/${secondId}`) return route.fulfill({ json: { artifact: secondArtifact, document: secondDocument } });
    if (path === `${base}/artifacts/${secondId}/document`) return route.fulfill({ json: secondDocument });
    if (path === `${base}/artifacts/${secondId}/jobs/latest`) return route.fulfill({ json: { job: null } });
    if (path === artifactBase) return route.fulfill({ json: { artifact, document: state.document } });
    if (path === `${artifactBase}/jobs/latest`) return route.fulfill({ json: { job: null } });
    if (path === `${artifactBase}/document` || path === `${base}/document`) {
      if (request.method() === "PUT") {
        state.writes.push(request.postDataJSON());
        if (state.saveStatus !== 200) return route.fulfill({ status: state.saveStatus, json: { error: { code: state.saveStatus === 409 ? "revision_conflict" : "dependency_unavailable", message: "Save unavailable", currentRevision: 7 } } });
        state.document = { ...request.postDataJSON().spec, revision: state.document.revision + 1 };
      }
      return route.fulfill({ json: state.document });
    }
    if (path === `${artifactBase}/versions`) return route.fulfill({ json: { items: [{ revision: 1, createdAt: project.createdAt }], limit: 20, offset: 0 } });
    if (path === `${artifactBase}/versions/1`) return route.fulfill({ json: state.snapshot });
    if (path === `${artifactBase}/restore`) {
      state.restores++;
      state.document = { ...state.snapshot, revision: state.document.revision + 1 };
      return route.fulfill({ json: state.document });
    }
    if (path === `/api/v1/assets/${assetId}`) return route.fulfill(state.imageStatus === 200
      ? { contentType: "image/png", body: Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=", "base64") }
      : { status: state.imageStatus, body: "" });
    return route.fallback();
  });
  return state;
}

test("R11-T01/T03: real artifact canvas renders layers and saves inline text through its owner", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await editorAPI(page);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}?mode=edit`);
  await expect(page.getByText("Saved · version 1", { exact: true })).toBeVisible();
  const canvas = page.getByTestId("canvas-host-svg");
  const inspectorBox = await page.getByLabel("Title", { exact: true }).boundingBox();
  const canvasBox = await canvas.boundingBox();
  expect(inspectorBox).not.toBeNull();
  expect(canvasBox).not.toBeNull();
  expect(canvasBox!.y - inspectorBox!.y - inspectorBox!.height).toBeLessThan(100);
  await page.screenshot({ path: info.outputPath("r11-editor-before-or-after.png"), fullPage: true });
  await expect(canvas).toHaveAttribute("viewBox", "0 0 1080 1440");
  await expect(canvas.locator('[data-element-id="panel-01"] rect')).toHaveAttribute("fill", "#E8F3F0");
  await expect(canvas.locator("image")).toHaveAttribute("href", `/api/v1/assets/${assetId}`);
  await canvas.getByTestId("text-layer-title-01").dblclick();
  await canvas.getByTestId("textarea-title-01").fill("Edited on the actual canvas");
  await canvas.getByTestId("textarea-title-01").press("Enter");
  await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Edited on the actual canvas");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Saved · version 2", { exact: true })).toBeVisible();
  expect(state.writes).toHaveLength(1);
  expect(state.writes[0].baseRevision).toBe(1);
  expect(state.writes[0].spec.documentId).toBe(artifactId);
  expect(state.writes[0].spec.revision).toBe(1);
  await page.reload();
  await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Edited on the actual canvas");
  await expect(page.getByText("Saved · version 2", { exact: true })).toBeVisible();
});

for (const status of [409, 503]) {
  test(`R11-T06: save ${status} keeps canvas draft and offers explicit recovery`, async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
    const state = await editorAPI(page);
    state.saveStatus = status;
    await page.goto(`/projects/${projectId}/artifacts/${artifactId}?mode=edit`);
    const canvas = page.getByTestId("canvas-host-svg");
    await canvas.getByTestId("text-layer-title-01").dblclick();
    await canvas.getByTestId("textarea-title-01").fill("Keep my canvas draft");
    await canvas.getByTestId("textarea-title-01").press("Enter");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByRole("region", { name: "Save document" }).getByRole("alert")).toBeVisible();
    await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Keep my canvas draft");
    expect(state.writes).toHaveLength(1);
    await page.getByRole("button", { name: "Load latest version", exact: true }).click();
    await page.getByRole("button", { name: "Keep draft", exact: true }).click();
    await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Keep my canvas draft");
    expect(state.writes).toHaveLength(1);
  });
}

test("R11-T02/T07: restore updates committed canvas and clears missing selection without another PUT", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await editorAPI(page);
  state.snapshot = { ...state.snapshot, elements: state.snapshot.elements.filter(element => element.id !== "title-01") };
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}?mode=edit`);
  const canvas = page.getByTestId("canvas-host-svg");
  await canvas.getByTestId("text-layer-title-01").click();
  await expect(canvas.getByTestId("selection-overlay")).toHaveAttribute("id", "selection-overlay-title-01");
  await canvas.locator('[data-canvas-bg="true"]').click({ position: { x: 5, y: 5 } });
  await expect(canvas.getByTestId("selection-overlay")).toHaveCount(0);
  await canvas.getByTestId("text-layer-title-01").dblclick();
  await canvas.getByTestId("textarea-title-01").fill("Saved before restoring");
  await canvas.getByTestId("textarea-title-01").press("Enter");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Saved · version 2", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
  await page.getByRole("button", { name: "Xem trước phiên bản r1", exact: true }).click();
  let releaseRestore!: () => void;
  const restoreGate = new Promise<void>(resolve => { releaseRestore = resolve; });
  let pendingRestores = 0;
  await page.route(`**${artifactBase}/restore`, async route => { pendingRestores++; await restoreGate; await route.fallback(); });
  try {
    await page.getByRole("button", { name: "Khôi phục bản này (r1)", exact: true }).click();
    await page.getByRole("button", { name: "Xác nhận thay thế bản nháp", exact: true }).click();
    await expect.poll(() => pendingRestores).toBe(1);
    await expect(page.getByLabel("Title", { exact: true })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Saving…", exact: true })).toBeDisabled();
    releaseRestore();
    await expect(page.getByText("Saved · version 3", { exact: true })).toBeVisible();
    await expect(canvas.getByTestId("text-layer-title-01")).toHaveCount(0);
    await expect(canvas.getByTestId("selection-overlay")).toHaveCount(0);
    expect(state.restores).toBe(1);
    expect(state.writes).toHaveLength(1);
    await expect(page.getByRole("button", { name: "Save", exact: true })).toBeDisabled();
    await page.reload();
    await expect(page.getByText("Saved · version 3", { exact: true })).toBeVisible();
    expect(state.writes).toHaveLength(1);
  } finally { releaseRestore(); }
});

for (const status of [401, 404]) {
  test(`R11-T08: image ${status} shows fallback without losing canvas or changing its draft`, async ({ page, context, baseURL }) => {
    await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
    const state = await editorAPI(page);
    state.imageStatus = status;
    await page.goto(`/projects/${projectId}/artifacts/${artifactId}?mode=edit`);
    const canvas = page.getByTestId("canvas-host-svg");
    await expect(canvas.getByText("Image could not be loaded", { exact: true })).toBeVisible();
    await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Quy trình thực hiện đồ án");
    expect(state.writes).toHaveLength(0);
  });
}

test("R11-T08: canvas demo remains controlled, editable and resettable", async ({ page }) => {
  await page.goto("/canvas-demo");
  const canvas = page.getByTestId("canvas-host-svg");
  await canvas.getByTestId("text-layer-title-01").dblclick();
  await canvas.getByTestId("textarea-title-01").fill("Demo controlled edit");
  await canvas.getByTestId("textarea-title-01").press("Enter");
  await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Demo controlled edit");
  await page.getByRole("button", { name: "Nạp lại Fixture", exact: true }).click();
  await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Quy trình thực hiện đồ án");
  await page.getByRole("checkbox").check();
  await canvas.getByTestId("text-layer-title-01").dblclick();
  await expect(canvas.getByTestId("textarea-title-01")).toHaveCount(0);
});

test("R11-T04: real loading and pending save cannot mutate canvas", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await editorAPI(page);
  let releaseLoad!: () => void;
  let releaseSave!: () => void;
  const loadGate = new Promise<void>(resolve => { releaseLoad = resolve; });
  const saveGate = new Promise<void>(resolve => { releaseSave = resolve; });
  let reads = 0;
  let saves = 0;
  await page.route(`**${artifactBase}/document`, async route => {
    if (route.request().method() === "GET") { reads++; await loadGate; }
    else { saves++; await saveGate; }
    await route.fallback();
  });
  try {
    await page.goto(`/projects/${projectId}/artifacts/${artifactId}?mode=edit`);
    await expect.poll(() => reads).toBe(1);
    await expect(page.getByTestId("canvas-host-svg")).toHaveCount(0);
    releaseLoad();
    const canvas = page.getByTestId("canvas-host-svg");
    await canvas.getByTestId("text-layer-title-01").dblclick();
    await canvas.getByTestId("textarea-title-01").fill("One accepted change");
    await canvas.getByTestId("textarea-title-01").press("Enter");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect.poll(() => saves).toBe(1);
    await expect(page.getByLabel("Title", { exact: true })).toBeDisabled();
    await canvas.getByTestId("text-layer-title-01").dblclick();
    await expect(canvas.getByTestId("textarea-title-01")).toHaveCount(0);
    releaseSave();
    await expect(page.getByText("Saved · version 2", { exact: true })).toBeVisible();
    await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("One accepted change");
    expect(state.writes).toHaveLength(1);
  } finally { releaseLoad(); releaseSave(); }
});

test("R11-T02: switching artifacts through the workspace does not carry the prior selection", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await editorAPI(page);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}?mode=edit`);
  const canvas = page.getByTestId("canvas-host-svg");
  await canvas.locator('[data-element-id="panel-01"]').click({ position: { x: 5, y: 5 } });
  await expect(canvas.getByTestId("selection-overlay")).toHaveAttribute("id", "selection-overlay-panel-01");
  await page.getByRole("button", { name: "Second canvas", exact: true }).click();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await expect(canvas.getByTestId("text-layer-title-01")).toHaveText("Independent second artifact");
  await expect(canvas.locator("#selection-overlay-panel-01")).toHaveCount(0);
});
