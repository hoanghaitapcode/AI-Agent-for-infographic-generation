import { expect, test, type Page } from "../fixtures";
import { planningCapabilities } from "./planning-capabilities";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const sourceId = "33333333-3333-4333-8333-333333333333";
const briefId = "44444444-4444-4444-8444-444444444444";
const analysisId = "55555555-5555-4555-8555-555555555555";
const jobId = "66666666-6666-4666-8666-666666666666";
const candidateId = "77777777-7777-4777-8777-777777777777";
const draftId = "88888888-8888-4888-8888-888888888888";
const createdAt = "2026-12-18T00:00:00Z";
const routePath = `/projects/${projectId}/artifacts/${artifactId}`;
const planningPath = `/api/v1${routePath}/planning`;
const points = ["Sort paper.", "Keep glass dry.", "Rinse bottles.", "Return cans."];

async function contentDraftFixture(page: Page) {
  const scope = { projectId, artifactId, createdAt };
  const text = points.join("\n");
  const units = points.map((quote, i) => ({
    id: `u${i}`, kind: "instruction", text: quote, priority: i < 2 ? "required" : "optional",
    evidence: [{ sourceId, start: text.indexOf(quote), end: text.indexOf(quote) + quote.length, quote }], facts: [],
  }));
  const sections = units.map((unit, i) => ({
    id: `s${i}`, heading: `Step ${i + 1}`, text: unit.text, unitIds: [unit.id], preservedFactIds: [], origin: "source",
  }));
  const workspace = {
    projectId, artifactId, version: 3, sourceId, briefId, analysisId, directionSetId: null, directionId: null,
    outlineId: null as string | null, approvedOutlineId: null,
  };
  const candidate = {
    ...scope, id: candidateId, status: "draft", contentHash: "hash-1", sourceId, briefId, analysisId,
    pages: [
      { id: "sort", title: "Sort", sections: sections.slice(0, 2) },
      { id: "return", title: "Return", sections: sections.slice(2) },
    ],
    requiredUnitIds: ["u0", "u1"], omittedUnits: [], repetitions: [], acknowledgments: [],
  };
  const job = {
    ...scope, id: jobId, kind: "outline", status: "succeeded", inputRefs: { analysisId, briefId },
    baseWorkspaceVersion: 3, idempotencyKey: "", result: { resourceType: "outline", id: candidateId },
    error: null, providerMode: "mock", updatedAt: createdAt,
  };
  const reads: Record<string, unknown> = {
    "/api/v1/auth/me": { user: { id: projectId, displayName: "Alex", email: "alex@example.com" } },
    "/api/v1/capabilities": planningCapabilities,
    [`/api/v1/projects/${projectId}`]: { project: { id: projectId, name: "Recycling", createdAt, updatedAt: createdAt } },
    [`/api/v1/projects/${projectId}/artifacts`]: { items: [{ id: artifactId, projectId, name: "Article", prompt: "", revision: 1, updatedAt: createdAt }] },
    "/workspace": { workspace, articlePlanning: { enabled: true, schemaVersion: 1 },
      generationBatch: { enabled: true, providerMode: "mock", maxPages: 5, compilerVersion: "s4-r1" } },
    [`/sources/${sourceId}`]: { source: { ...scope, id: sourceId, title: "Recycling", text } },
    [`/briefs/${briefId}`]: { brief: { ...scope, id: briefId, goal: "guide", audience: "General readers",
      detail: "standard", contentLanguage: "vi", desiredPageCount: 2, mustKeepNotes: points.slice(0, 2) } },
    [`/analyses/${analysisId}`]: { analysis: {
      ...scope, id: analysisId, sourceId, briefId, topic: "Recycling", mainMessage: "Recycle at home", units,
      ambiguities: [], unmetMustKeepNotes: [], provider: { mode: "mock", model: "scripted", promptVersion: "test", calls: 1 },
    } },
    "/jobs": { items: [] },
    [`/jobs/${jobId}`]: { job },
    [`/outlines/${candidateId}`]: { outline: candidate, issues: [] },
    "/generation-batches": { items: [] },
  };
  const writes: string[] = [];
  const saves: Record<string, unknown>[] = [];
  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname.replace(planningPath, "");
    if (request.method() === "GET" && path in reads) return route.fulfill({ json: reads[path] });
    if (request.method() !== "POST") return route.fallback();
    const body = request.postDataJSON();
    writes.push(path);
    if (path === "/outline-jobs") {
      expect(body).toEqual({ analysisId, briefId, baseWorkspaceVersion: 3, mode: "content-first", idempotencyKey: expect.any(String) });
      job.idempotencyKey = body.idempotencyKey;
      return route.fulfill({ status: 202, json: { job: { ...job, status: "queued", result: null } } });
    }
    if (path === "/outline-drafts") {
      expect(body).toMatchObject({ baseWorkspaceVersion: 3, parentOutlineId: candidateId, idempotencyKey: expect.any(String) });
      saves.push(body.content);
      workspace.version++;
      workspace.outlineId = draftId;
      const edited = body.content.pages[1].sections[2];
      if (edited) edited.origin = "user";
      const saved = {
        outline: { ...candidate, ...body.content, id: draftId, parentOutlineId: candidateId, contentHash: "hash-2", contentHashVersion:"v2" },
        issues: edited
          ? [{ code: "user_origin_review", severity: "warning", pageId: "return", sectionId: "s1", message: "Edited section" }]
          : body.content.pages[0].sections.length === 1
            ? [{ code: "required_unit_missing", severity: "warning", unitId: "u0", message: "Missing point" }]
            : null, // Older save responses omitted an empty issue list.
      };
      reads[`/outlines/${draftId}`] = saved;
      return route.fulfill({ status: 201, json: { ...saved, workspace } });
    }
    return route.fallback();
  });
  return { writes, saves };
}

test("active analysis can become an editable draft without a presentation", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const { writes, saves } = await contentDraftFixture(page);
  await page.goto(`${routePath}?mode=analysis`);
  await expect(page.getByText("In use")).toBeVisible();
  const generate = page.getByRole("button", { name: "Generate outline from analysis" });
  await expect(generate).toBeEnabled();
  await generate.click();
  const first = page.getByRole("article", { name: "Image 1" });
  await first.getByLabel("Section text").nth(1).fill("Dry the glass.");
  await first.getByLabel("Move to image…").nth(1).selectOption("return");
  const save = page.getByRole("button", { name: "Save draft" });
  await save.click();
  await expect(save).toBeDisabled();
  expect(saves).toMatchObject([{ pages: [
    { id: "sort", sections: [{ id: "s0" }] },
    { id: "return", sections: [{ id: "s2" }, { id: "s3" }, { id: "s1", text: "Dry the glass.", unitIds: ["u1"] }] },
  ] }]);
  await page.reload();
  const second = page.getByRole("article", { name: "Image 2" });
  await expect(second.getByLabel("Section text").nth(2)).toHaveValue("Dry the glass.");
  await second.getByText("Linked source points").nth(2).click();
  await expect(second.getByText("Keep glass dry.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Approve outline" })).toBeEnabled();
  await expect(page.getByRole("button", { name: "Generate 2 images" })).toHaveCount(0);
  expect(writes).toEqual(["/outline-jobs", "/outline-drafts"]);
});

test("a candidate can be saved immediately or edited and saved with incomplete coverage", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const { writes } = await contentDraftFixture(page);
  await page.goto(`${routePath}?mode=analysis`);
  await page.getByRole("button", { name: "Generate outline from analysis" }).click();
  const save = page.getByRole("button", { name: "Save draft" });
  await expect(save).toBeEnabled();
  await page.getByRole("button", { name: "Delete section" }).first().click();
  await save.click();
  await expect(save).toBeDisabled();
  await page.reload();
  await expect(page.getByText("Missing required unit: Sort paper.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Approve outline" })).toBeDisabled();
  expect(writes).toEqual(["/outline-jobs", "/outline-drafts"]);
});

test("reloading unsaved edits restores the candidate parent for the first save", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const { writes, saves } = await contentDraftFixture(page);
  await page.goto(`${routePath}?mode=analysis`);
  await page.getByRole("button", { name: "Generate outline from analysis" }).click();
  const title = page.getByLabel("Image title").first();
  await expect(title).toBeEditable();
  await expect(page.getByLabel("Article text")).toBeEditable();
  await title.fill("Keep materials separate");
  await page.reload();
  await expect(title).toHaveValue("Keep materials separate");
  await expect(page.getByLabel("Article text")).toBeDisabled();
  await expect(page.getByLabel("Audience")).toBeDisabled();
  await expect(page.getByRole("button", { name: "Analyze content" })).toBeDisabled();
  await expect(page.getByRole("button", { name: "View suggestions" })).toBeDisabled();
  const save = page.getByRole("button", { name: "Save draft" });
  await expect(save).toBeEnabled();
  await save.click();
  await expect(save).toBeDisabled();
  await expect(page.getByLabel("Article text")).toBeEditable();
  await expect(page.getByLabel("Audience")).toBeEditable();
  expect(saves).toMatchObject([{ pages: [{ title: "Keep materials separate" }, { title: "Return" }] }]);
  expect(writes).toEqual(["/outline-jobs", "/outline-drafts"]);
});

test("a stale workspace blocks further outline requests until the saved version is loaded", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  await contentDraftFixture(page);
  await page.route("**/planning/outline-jobs", route => route.fulfill({
    status: 409, json: { error: { code: "workspace_conflict", message: "Workspace changed" } },
  }), { times: 1 });
  await page.goto(`${routePath}?mode=analysis`);
  const generate = page.getByRole("button", { name: "Generate outline from analysis" });
  await generate.click();
  const reload = page.getByRole("button", { name: "Load saved version" });
  await expect(reload).toBeVisible();
  await expect(generate).toBeDisabled();
  await expect(page.getByRole("button", { name: "View suggestions" })).toBeDisabled();
  await reload.click();
  await expect(generate).toBeEnabled();
  await expect(reload).toHaveCount(0);
});

test("after a polling timeout, checking status resumes the same outline job", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const { writes } = await contentDraftFixture(page);
  let running = true;
  await page.route(`**/planning/jobs/${jobId}`, route => running ? route.fulfill({ json: { job: {
    id: jobId, projectId, artifactId, kind: "outline", baseWorkspaceVersion: 3, inputRefs: { analysisId, briefId },
    status: "running", result: null, error: null, providerMode: "mock", createdAt, updatedAt: createdAt,
  } } }) : route.fallback());
  await page.goto(`${routePath}?mode=analysis`);
  await page.clock.install();
  const poll = page.waitForResponse(`**/planning/jobs/${jobId}`);
  await page.getByRole("button", { name: "Generate outline from analysis" }).click();
  await poll;
  await page.clock.fastForward(181_000);
  const check = page.getByRole("button", { name: "Check status" });
  await expect(check).toBeEnabled();
  running = false;
  await check.click();
  await expect(page.getByRole("button", { name: "Save draft" })).toBeEnabled();
  expect(writes).toEqual(["/outline-jobs"]);
});
