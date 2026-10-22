import { expect, test, type Page } from "@playwright/test";
import source from "../../../docs/contracts/fixtures/document-example.json";
import type { DocumentSpec } from "../../src/features/editor/types";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const userId = "22222222-2222-4222-8222-222222222222";

async function historyAPI(page: Page, artifact = false) {
  const document: DocumentSpec = { ...structuredClone(source as DocumentSpec), documentId: artifact ? artifactId : source.documentId, revision: 1 };
  const state = { document, userId, authenticated: true, logoutCalls: 0, meCalls: 0, historyCalls: 0, writes: 0, failHistory: false, saveStatus: 200 };
  const project = { id: projectId, name: "History project", createdAt: "2026-10-22T00:00:00Z", updatedAt: "2026-10-22T00:00:00Z" };
  const item = { ...project, id: artifactId, projectId, name: "History artifact", prompt: "", revision: 1 };
  const base = `/api/v1/projects/${projectId}`;
  const documentBase = artifact ? `${base}/artifacts/${artifactId}` : base;
  await page.route("**/api/v1/**", async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const user = { id: state.userId, displayName: "History user", email: "history@example.com" };
    if (path.endsWith("/auth/me")) { state.meCalls++; return route.fulfill(state.authenticated ? { json: { user } } : { status: 401, json: { error: { code: "unauthenticated", message: "Expired" } } }); }
    if (path.endsWith("/auth/logout")) { state.authenticated = false; state.logoutCalls++; return route.fulfill({ json: { message: "Logged out" } }); }
    if (path.endsWith("/auth/login")) { state.authenticated = true; return route.fulfill({ json: { user } }); }
    if (path === "/api/v1/projects") return route.fulfill({ json: { items: [project], limit: 12, offset: 0 } });
    if (path === base) return route.fulfill({ json: { project } });
    if (path === `${base}/artifacts`) return route.fulfill({ json: { items: [item] } });
    if (path === `${base}/artifacts/${artifactId}`) return route.fulfill({ json: { artifact: item, document: state.document } });
    if (path === `${documentBase}/document`) {
      if (request.method() === "PUT") {
        state.writes++;
        if (state.saveStatus !== 200) return route.fulfill({ status: state.saveStatus, json: { error: { code: "unauthenticated", message: "Session expired" } } });
        state.document = { ...request.postDataJSON().spec, revision: state.document.revision + 1 };
      }
      return route.fulfill({ json: state.document });
    }
    if (path === `${documentBase}/versions`) {
      state.historyCalls++;
      return route.fulfill(state.failHistory
        ? { status: 503, json: { error: { code: "dependency_unavailable", message: "History unavailable" } } }
        : { json: { items: [{ revision: state.document.revision, createdAt: project.createdAt }], limit: 20, offset: 0 } });
    }
    if (path === `${documentBase}/versions/1`) return route.fulfill({ json: { ...(state.userId === userId ? document : state.document), revision: 1 } });
    return route.fulfill({ status: 404, json: { error: { code: "not_found", message: "Fixture endpoint not found" } } });
  });
  return state;
}

test("R10-T04: account-dialog logout then login keeps history isolated on the real workspace flow", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await historyAPI(page, true);
  await page.goto(`/projects/${projectId}/artifacts/${artifactId}?mode=edit`);
  await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
  await page.getByRole("button", { name: "Xem trước phiên bản r1", exact: true }).click();
  await page.getByRole("button", { name: "Đóng xem trước", exact: true }).click();
  await page.getByRole("link", { name: "Back to projects", exact: true }).click();
  await page.getByRole("button", { name: "Open account and settings", exact: true }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Log out", exact: true }).click();
  await expect(page).toHaveURL(/\/login$/);
  expect(state.logoutCalls).toBe(1);
  state.userId = "33333333-3333-4333-8333-333333333333";
  state.document = { ...state.document, elements: state.document.elements.map(element => element.kind === "text" ? { ...element, text: "New account's private document" } : element) };
  await page.getByLabel("Email", { exact: true }).fill("history@example.com");
  await page.getByLabel("Password", { exact: true }).fill("TestPassword123!");
  await page.getByRole("button", { name: "Log in", exact: true }).click();
  await page.getByRole("link", { name: "Open project", exact: true }).click();
  await page.getByRole("button", { name: "Edit", exact: true }).click();
  await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
  await page.getByRole("button", { name: "Xem trước phiên bản r1", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("New account's private document");
  expect(state.historyCalls).toBe(2);
  expect(state.writes).toBe(0);
});

test("R10-T01/T08: verifying a different account drops the old preview without applying its unsaved draft", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await historyAPI(page);
  await page.goto(`/projects/${projectId}/edit`);
  const title = page.getByLabel("Title", { exact: true });
  await title.fill("Account A unsaved draft");
  state.saveStatus = 401;
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("region", { name: "Restore session", exact: true })).toBeVisible();
  await expect(title).toHaveValue("Account A unsaved draft");
  await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
  await page.getByRole("button", { name: "Xem trước phiên bản r1", exact: true }).click();
  await page.getByRole("button", { name: "Đóng xem trước", exact: true }).click();
  state.userId = "33333333-3333-4333-8333-333333333333";
  state.document = { ...state.document, elements: state.document.elements.map(element => element.kind === "text" ? { ...element, text: "Account B document" } : element) };
  await page.getByRole("button", { name: "Check session", exact: true }).click();
  await expect(title).toHaveValue("Account B document");
  await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
  await page.getByRole("button", { name: "Xem trước phiên bản r1", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("Account B document");
  expect(state.writes).toBe(1);
});

test("R10-T07: the legacy editor resolves actual session identity once before reading history", async ({ page, context, baseURL }) => {
  await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
  const state = await historyAPI(page);
  await page.goto(`/projects/${projectId}/edit`);
  await expect(page.getByText("Saved · version 1", { exact: true })).toBeVisible();
  await expect.poll(() => state.meCalls).toBe(1);
  await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
  await expect(page.getByText("Phiên bản r1", { exact: true })).toBeVisible();
  expect(state.meCalls).toBe(1);
  expect(state.historyCalls).toBe(1);
});

for (const artifact of [false, true]) {
  test(`R10-T05/T06/T08: ${artifact ? "artifact" : "legacy"} preview preserves draft and commits invalidate history`, async ({ page, context, baseURL }, info) => {
    await context.addCookies([{ name: "infocraft_locale", value: "en", url: baseURL! }]);
    const state = await historyAPI(page, artifact);
    await page.goto(artifact ? `/projects/${projectId}/artifacts/${artifactId}?mode=edit` : `/projects/${projectId}/edit`);
    const title = page.getByLabel("Title", { exact: true });
    await expect(title).toBeVisible();
    await title.fill("Keep this unsaved title");
    await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
    await page.getByRole("button", { name: "Xem trước phiên bản r1", exact: true }).click();
    await expect(page.getByRole("dialog")).toContainText("Read-only");
    await page.getByRole("button", { name: "Đóng xem trước", exact: true }).click();
    await page.getByRole("button", { name: /Văn bản AI/ }).click();
    await expect(title).toHaveValue("Keep this unsaved title");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByText("Saved · version 2", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
    await expect(page.getByText("Phiên bản r2", { exact: true })).toBeVisible();
    await expect(page.getByText("Phiên bản r1", { exact: true })).toHaveCount(0);
    await page.getByRole("button", { name: /Văn bản AI/ }).click();
    await title.fill("Commit stays saved when history is unavailable");
    state.failHistory = true;
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByText("Saved · version 3", { exact: true })).toBeVisible();
    await page.getByRole("button", { name: /Lịch sử & Xuất/ }).click();
    await expect(page.getByText("History unavailable", { exact: true })).toBeVisible();
    await expect(page.getByText("Saved · version 3", { exact: true })).toBeVisible();
    expect(state.writes).toBe(2);
    expect(state.meCalls).toBe(1);
    await page.screenshot({ path: info.outputPath("history-commit-failure.png"), fullPage: true });
  });
}
