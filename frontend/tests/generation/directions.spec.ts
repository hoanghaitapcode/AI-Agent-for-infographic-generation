import { expect, test, type Page } from "../fixtures";
import { planningCapabilities } from "./planning-capabilities";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const sourceId = "33333333-3333-4333-8333-333333333333";
const briefId = "44444444-4444-4444-8444-444444444444";
const analysisId = "55555555-5555-4555-8555-555555555555";
const setId = "66666666-6666-4666-8666-666666666666";
const createdAt = "2026-11-11T00:00:00Z";
const routePath = `/projects/${projectId}/artifacts/${artifactId}?mode=analysis`;
const projectPath = `/api/v1/projects/${projectId}`;
const planningPath = `${projectPath}/artifacts/${artifactId}/planning`;
const texts = ["Sort waste at home.", "Store dry items.", "Bring waste to the collection point."];
const text = texts.join("\n");

async function directionsFixture(page: Page, { saved = false, loseResponses = false } = {}) {
  const scope = { projectId, artifactId, createdAt };
  const project = { id: projectId, name: "Recycling", createdAt, updatedAt: createdAt };
  const artifact = { id: artifactId, projectId, name: "Article", prompt: "", revision: 1, updatedAt: createdAt };
  const source = { ...scope, id: sourceId, title: "Recycling", text };
  const brief = {
    ...scope, id: briefId, goal: "guide", audience: "General readers", detail: "standard",
    contentLanguage: "vi", desiredPageCount: "auto", mustKeepNotes: [],
  };
  let start = 0;
  const units = texts.map((value, index) => {
    const evidence = { sourceId, start, end: start + value.length, quote: value };
    start += value.length + 1;
    return { id: `u${index}`, kind: "instruction", text: value, priority: "required", evidence: [evidence], facts: [] };
  });
  const analysis = {
    ...scope, id: analysisId, sourceId, briefId, topic: "Recycling", mainMessage: "Three simple recycling steps",
    units, ambiguities: [], unmetMustKeepNotes: [],
    provider: { mode: "mock", model: "scripted", promptVersion: "test", calls: 1, inputTokens: null, outputTokens: null },
  };
  const directionSet = {
    ...scope, id: setId, analysisId, briefId, catalogVersion: "s4-r1",
    options: [
      { id: "process", format: "process", layoutId: "linear-progression", style: "friendly", palette: "green", reason: "Three instructions appear in source order.", supportingUnitIds: ["u0", "u1", "u2"] },
      { id: "list", format: "list", style: "friendly", palette: "green", reason: "All three points can be read as a list.", supportingUnitIds: ["u0", "u1", "u2"] },
    ],
    unavailable: [{ format: "timeline", reason: "No events with complete dates." }],
  };
  let workspace = {
    projectId, artifactId, version: 3, sourceId, briefId, analysisId,
    directionSetId: saved ? setId : null, directionId: saved ? "process" : null,
    outlineId: saved ? "77777777-7777-4777-8777-777777777777" : null,
    approvedOutlineId: saved ? "88888888-8888-4888-8888-888888888888" : null,
  };
  const posts: Record<string, unknown>[] = [];
  const puts: Record<string, unknown>[] = [];
  const unhandled: string[] = [];
  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const method = request.method();
    if (method === "GET" && path === "/api/v1/capabilities") return route.fulfill({ json: planningCapabilities });
    if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: projectId, displayName: "Alex", email: "alex@example.com" } } });
    if (path === projectPath) return route.fulfill({ json: { project } });
    if (path === `${projectPath}/artifacts`) return route.fulfill({ json: { items: [artifact] } });
    const suffix = path.startsWith(planningPath) ? path.slice(planningPath.length) : "";
    if (suffix === "/workspace" && method === "GET") return route.fulfill({ json: { workspace, articlePlanning: { enabled: true, schemaVersion: 1 } } });
    if (suffix === `/sources/${sourceId}`) return route.fulfill({ json: { source } });
    if (suffix === `/briefs/${briefId}`) return route.fulfill({ json: { brief } });
    if (suffix === `/analyses/${analysisId}`) return route.fulfill({ json: { analysis } });
    if (suffix === "/jobs") return route.fulfill({ json: { items: [] } });
    if (suffix === `/direction-sets/${setId}`) return route.fulfill({ json: { directionSet } });
    if (workspace.outlineId && suffix === `/outlines/${workspace.outlineId}` && method === "GET") {
      return route.fulfill({ json: { outline: {
        ...scope, id: workspace.outlineId, status: "draft", contentHash: "hash-1", sourceId, briefId, analysisId,
        directionSetId: setId, directionId: "process", style: "friendly", palette: "green",
        pages: [{ id: "page-1", title: "Recycling", sections: units.map(unit => ({
          id: `section-${unit.id}`, heading: unit.text, text: unit.text, unitIds: [unit.id], preservedFactIds: [], origin: "source",
        })) }],
        requiredUnitIds: units.map(unit => unit.id), omittedUnits: [], repetitions: [], acknowledgments: [],
      }, issues: [] } });
    }
    if (suffix === "/direction-sets" && method === "POST") {
      const body = request.postDataJSON();
      expect(body).toMatchObject({ analysisId, briefId, baseWorkspaceVersion: workspace.version });
      posts.push(body);
      if (loseResponses && posts.length === 1) return route.abort("failed");
      return route.fulfill({ status: 201, json: { directionSet } });
    }
    if (suffix === "/workspace" && method === "PUT") {
      const body = request.postDataJSON();
      expect(body).toMatchObject({ baseWorkspaceVersion: workspace.version, sourceId, briefId, analysisId, directionSetId: setId });
      puts.push(body);
      workspace = { ...workspace, version: workspace.version + 1, directionSetId: body.directionSetId, directionId: body.directionId, outlineId: null, approvedOutlineId: null };
      if (loseResponses) return route.abort("failed");
      return route.fulfill({ json: { workspace } });
    }
    unhandled.push(`${method} ${path}`);
    return route.abort("failed");
  });
  return { posts, puts, unhandled, workspace: () => workspace };
}

test("mobile directions require a choice and recover POST and PUT without new effects", async ({ page, context, baseURL }) => {
  await context.addCookies([
    { name: "infocraft_locale", value: "en", url: baseURL! },
    { name: "infocraft_theme", value: "dark", url: baseURL! },
  ]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  const state = await directionsFixture(page, { loseResponses: true });
  await page.goto(routePath);
  await expect(page.getByRole("button", { name: "View suggestions" })).toBeVisible();
  expect(state.posts).toHaveLength(0);
  await page.getByRole("button", { name: "View suggestions" }).click();
  await expect(page.getByRole("button", { name: "Retry suggestions" })).toBeVisible();
  await page.reload();
  expect(state.posts).toHaveLength(1);
  await page.getByRole("button", { name: "Retry suggestions" }).click();
  await expect(page.getByRole("radio")).toHaveCount(2);
  await expect(page.getByText("Linear progression", { exact: true })).toBeVisible();
  expect(state.posts[1]).toEqual(state.posts[0]);
  await expect(page.getByRole("radio").first()).not.toBeChecked();
  await expect(page.getByRole("radio").last()).not.toBeChecked();
  await expect(page.getByRole("button", { name: "Save presentation" })).toBeDisabled();
  await page.getByRole("radio", { name: /Process/ }).check();
  const support = page.getByText("View 3 supporting points").first();
  await support.focus();
  await support.press("Enter");
  const openedSupport = page.locator('section[aria-labelledby="direction-heading"] details[open]').first();
  await expect(openedSupport.locator("mark").first()).toHaveText(texts[0]);
  await expect(openedSupport.locator("mark").first()).toBeVisible();
  await page.getByText("Other formats", { exact: true }).click();
  await expect(page.getByText("No events with complete dates.")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  expect(state.puts).toHaveLength(0);
  await page.getByRole("button", { name: "Save presentation" }).click();
  await expect(page.getByRole("button", { name: "Retry save" })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("radio", { name: /Process/ })).toBeChecked();
  await expect(page.getByText("Presentation saved", { exact: true })).toBeVisible();
  expect(state.posts).toHaveLength(2);
  expect(state.puts).toHaveLength(1);
  expect(state.unhandled).toEqual([]);
});

test("changing a saved direction confirms outline invalidation and cancellation restores the saved radio", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await directionsFixture(page, { saved: true });
  await page.goto(routePath);
  await expect(page.getByRole("radio", { name: /Process/ })).toBeChecked();
  await page.getByRole("radio", { name: /^List / }).check();
  const save = page.getByRole("button", { name: "Save presentation" });
  await save.click();
  await expect(page.getByRole("dialog", { name: "Change presentation?" })).toBeVisible();
  await page.getByRole("button", { name: "Keep saved choice" }).click();
  await expect(page.getByRole("radio", { name: /Process/ })).toBeChecked();
  await expect(page.getByRole("radio", { name: /Process/ })).toBeFocused();
  expect(state.puts).toHaveLength(0);
  await page.getByRole("radio", { name: /^List / }).check();
  await save.click();
  await page.getByRole("button", { name: "Change and save" }).click();
  await expect(page.getByText("Presentation saved", { exact: true })).toBeVisible();
  expect(state.workspace()).toMatchObject({ directionId: "list", outlineId: null, approvedOutlineId: null, version: 4 });
  await expect(page.getByRole("button", { name: "Generate outline from selected presentation" })).toBeEnabled();
  await expect(page.getByRole("button", { name: "Approve outline" })).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("radio", { name: /^List / })).toBeChecked();
  expect(state.posts).toHaveLength(0);
  expect(state.puts).toHaveLength(1);
  expect(state.unhandled).toEqual([]);
});
