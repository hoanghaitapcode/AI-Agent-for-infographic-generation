import { createHash } from "node:crypto";
import { expect, test, type Page } from "../fixtures";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const sourceId = "33333333-3333-4333-8333-333333333333";
const briefId = "44444444-4444-4444-8444-444444444444";
const jobId = "55555555-5555-4555-8555-555555555555";
const analysisId = "66666666-6666-4666-8666-666666666666";
const createdAt = "2026-10-31T00:00:00Z";
const routePath = `/projects/${projectId}/artifacts/${artifactId}`;
const projectPath = `/api/v1/projects/${projectId}`;
const planningPath = `${projectPath}/artifacts/${artifactId}/planning`;
const sourceText = "😀 e\u0301 42 kg";
const quote = { sourceId, start: 5, end: 10, quote: "42 kg" };

async function setupPlanning(page: Page) {
  const project = { id: projectId, name: "Recycling", createdAt, updatedAt: createdAt };
  const artifact = { id: artifactId, projectId, name: "Article", prompt: "", revision: 1, updatedAt: createdAt };
  const scope = { projectId, artifactId, createdAt };
  const source = {
    ...scope, id: sourceId, title: "", text: sourceText, kind: "text", parentSourceId: null, provenance: null,
    contentHash: createHash("sha256").update(sourceText, "utf8").digest("hex"),
  };
  const brief = {
    ...scope, id: briefId, goal: "summarize", audience: "Người đọc phổ thông", detail: "standard",
    contentLanguage: "vi", desiredPageCount: "auto", mustKeepNotes: ["Năm thống kê"],
  };
  const analysis = {
    ...scope, id: analysisId, sourceId, briefId, topic: "Phân loại rác", mainMessage: "Tái chế đúng cách",
    units: [{ id: "u1", kind: "fact", priority: "required", text: "Khối lượng ghi nhận", evidence: [quote], facts: [{ id: "f1", literal: "42 kg", evidence: quote }] }],
    ambiguities: [{ id: "a1", message: "Chưa rõ thời gian đo.", unitIds: ["u1"] }], unmetMustKeepNotes: [0],
    provider: { mode: "mock", model: "scripted", promptVersion: "test", calls: 1, inputTokens: null, outputTokens: null },
  };
  let workspace = {
    projectId, artifactId, version: 0, sourceId: null as string | null, briefId: null as string | null,
    analysisId: null as string | null, directionSetId: null, directionId: null, outlineId: null, approvedOutlineId: null, updatedAt: null,
  };
  const puts: unknown[] = [];
  const enqueues: string[] = [];
  const unhandled: string[] = [];
  let key: string | null = null;
  let baseWorkspaceVersion = 0;
  const job = () => ({
    ...scope, id: jobId, kind: "analysis", status: "succeeded", idempotencyKey: key, baseWorkspaceVersion,
    inputRefs: { sourceId, briefId }, result: { resourceType: "analysis", id: analysisId }, error: null, providerMode: "mock",
    updatedAt: createdAt,
  });

  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    const method = request.method();
    if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: projectId, displayName: "Alex", email: "alex@example.com" } } });
    if (path === projectPath) return route.fulfill({ json: { project } });
    if (path === `${projectPath}/artifacts`) return route.fulfill({ json: { items: [artifact] } });
    const suffix = path.startsWith(planningPath) ? path.slice(planningPath.length) : "";
    if (suffix === "/workspace" && method === "GET") {
      return route.fulfill({ json: { workspace, articlePlanning: { enabled: true, schemaVersion: 1 } } });
    }
    if (suffix === "/workspace" && method === "PUT") {
      const body = request.postDataJSON();
      puts.push(body);
      expect(body.baseWorkspaceVersion).toBe(workspace.version);
      workspace = {
        ...workspace, sourceId: body.sourceId, briefId: body.briefId, analysisId: body.analysisId, version: workspace.version + 1,
      };
      if (body.analysisId) return route.abort("failed");
      return route.fulfill({ json: { workspace } });
    }
    if (suffix === "/sources" && method === "POST") {
      expect(request.postDataJSON()).toMatchObject({ text: sourceText, parentSourceId: null });
      return route.fulfill({ status: 201, json: { source } });
    }
    if (suffix === `/sources/${sourceId}`) return route.fulfill({ json: { source } });
    if (suffix === "/briefs" && method === "POST") {
      expect(request.postDataJSON().content.mustKeepNotes).toEqual(brief.mustKeepNotes);
      return route.fulfill({ status: 201, json: { brief } });
    }
    if (suffix === `/briefs/${briefId}`) return route.fulfill({ json: { brief } });
    if (suffix === "/analysis-jobs" && method === "POST") {
      const body = request.postDataJSON();
      expect(body).toMatchObject({ sourceId, briefId, baseWorkspaceVersion: workspace.version });
      key = body.idempotencyKey;
      baseWorkspaceVersion = body.baseWorkspaceVersion;
      enqueues.push(body.idempotencyKey);
      return route.abort("failed");
    }
    if (suffix === "/jobs") {
      expect(url.searchParams.get("kind")).toBe("analysis");
      const filter = url.searchParams.get("idempotencyKey");
      return route.fulfill({ json: { items: key && (!filter || filter === key) ? [job()] : [] } });
    }
    if (suffix === `/jobs/${jobId}`) return route.fulfill({ json: { job: job() } });
    if (suffix === `/analyses/${analysisId}`) return route.fulfill({ json: { analysis } });
    unhandled.push(`${method} ${path}`);
    return route.abort("failed");
  });
  return { puts, enqueues, unhandled };
}

test("recovers an analysis and a committed bind after lost responses", async ({ page, context, baseURL }) => {
  await context.addCookies([
    { name: "infocraft_locale", value: "en", url: baseURL! },
    { name: "infocraft_theme", value: "dark", url: baseURL! },
  ]);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ reducedMotion: "reduce" });
  const { puts, enqueues, unhandled } = await setupPlanning(page);
  await page.goto(`${routePath}?mode=analysis`);
  await page.getByLabel("Article text").fill(sourceText);
  await page.getByRole("button", { name: "Use this content" }).click();
  await page.getByLabel("Points to retain").fill("Năm thống kê");
  await page.getByRole("button", { name: "Save content brief" }).click();
  await page.getByRole("button", { name: "Analyze content" }).click();
  await page.getByRole("button", { name: "Check status" }).click();
  await expect(page.getByRole("heading", { name: "Phân loại rác" })).toBeVisible();
  await expect(page.getByText("Simulated result")).toBeVisible();
  await expect(page.getByText("Năm thống kê", { exact: true }).last()).toBeVisible();
  expect(enqueues).toHaveLength(1);
  expect(puts).toHaveLength(2);
  const disclosure = page.getByText("View source excerpt", { exact: true });
  await disclosure.focus();
  await disclosure.press("Enter");
  await expect(page.locator("mark").first()).toHaveText("42 kg");
  await expect(page.locator("mark").first()).toBeVisible();
  await expect(disclosure).toBeFocused();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByRole("button", { name: "Use analysis" }).click();
  await expect(page.getByRole("button", { name: "Retry save" })).toBeVisible();
  await page.reload();
  await expect(page.getByText("In use")).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry save" })).toHaveCount(0);
  expect(enqueues).toHaveLength(1);
  expect(puts).toHaveLength(3);
  expect(unhandled).toEqual([]);
});
