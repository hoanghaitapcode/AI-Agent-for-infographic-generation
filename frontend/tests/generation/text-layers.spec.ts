import { readFile } from "node:fs/promises";
import { expect, test, type Page } from "../fixtures";
import type { DocumentSpec, TextElement } from "../../src/features/editor/types";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "44444444-4444-4444-8444-444444444444";
const url = `/projects/${projectId}/artifacts/${artifactId}`;
const api = `/api/v1${url}`;
const date = "2026-10-25T00:00:00Z";
const longTitle = "Việt Nam có nhiều thành phố xanh\nĐi bộ mỗi ngày";
const initialTitle = "Thành phố xanh";
const savedBody = "Gần nhà, gần trường";

for (const [width, theme, edit] of [[390, "dark", "draft"], [1440, "light", "clean"], [320, "light", "saved"]] as const) {
  test(`MCP illustration arrives during ${edit} at ${width}px in ${theme}`, async ({ page, context, baseURL }, info) => {
    test.setTimeout(90000);
    await context.addCookies([
      { name: "infocraft_locale", value: "vi", url: baseURL! },
      { name: "infocraft_theme", value: theme, url: baseURL! },
    ]);
    await page.setViewportSize({ width, height: 850 });
    const cdp = edit === "draft" ? await context.newCDPSession(page) : null;
    await cdp?.send("Emulation.setTouchEmulationEnabled", { enabled: true });
    const state = await savedVersions(page);
    const assetId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    const job = { projectId, artifactId, jobId: "reading", baseRevision: 2, targetId: "mcp-illustration",
      idempotencyKey: "mcp:reading", prompt: "An open book", status: "running", resultAssetId: "" };
    const locks = { content: false, size: false, position: false };
    const text = (id: string, value: string, y: number): TextElement => ({
      id, kind: "text", role: id === "title" ? "heading" : "body", locks, text: value,
      frame: { x: 100, y, width: 880, height: 144 },
      style: id === "title" ? { fontSize: 84, fontWeight: "700", textAlign: "center", color: "#10574D" }
        : { fontSize: 56, fontWeight: "600", textAlign: "left", color: "#18312F" },
    });
    state.document = { ...state.document, revision: 2, canvas: { width: 1080, height: 1440, backgroundColor: "#ffffff" },
      elements: [
        { kind: "image", id: job.targetId, assetId: null, fit: "contain", altText: "Book", locks,
          frame: { x: 100, y: 300, width: 880, height: 374 } },
        text("title", "Đọc sách 7 ngày", 96), text("point-1", "Mỗi ngày đọc 15 phút", 853), text("point-2", "Ghi lại 1 ý chính", 1025),
        ...[829, 1001].map((y, i) => ({ id: "divider-" + i, kind: "shape" as const, shapeType: "rectangle" as const,
          frame: { x: 100, y, width: 880, height: 5 }, locks, style: { fill: "#70B6A5", stroke: "#70B6A5", strokeWidth: 0 } })),
      ] };
    state.revisions.set(2, state.document);
    await page.route("**/jobs/latest", route => route.fulfill({ json: { job } }));
    await page.route("**/jobs/reading", route => route.fulfill({ json: job }));
    await page.route("**/assets/" + assetId, route => route.fulfill({ contentType: "image/png",
      path: process.env.MCP_TEST_PNG || "../backend/testdata/placeholder.png" }));
    await page.goto(url + "?mode=layers");
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    await expect(page.getByText(/Đang tạo ảnh minh họa/)).toBeVisible();
    const input = page.getByLabel("Tiêu đề", { exact: true });
    const save = page.getByRole("button", { name: "Lưu", exact: true });
    const title = edit === "clean" ? "Đọc sách 7 ngày" : "Đọc sách 9 ngày";
    if (edit !== "clean") await input.fill(title);
    if (cdp) {
      await page.route("**/jobs/reading", route => route.abort("internetdisconnected"));
      await expect(page.getByRole("button", { name: "Kiểm tra lại" })).toBeVisible();
      await expect(input).toHaveValue(title);
      await page.unroute("**/jobs/reading");
      await page.route("**/jobs/reading", route => route.fulfill({ json: job }));
      await page.getByRole("button", { name: "Kiểm tra lại" }).click();
      const frame = page.locator('[data-move-frame="title"]');
      await frame.scrollIntoViewIfNeeded();
      const box = (await frame.boundingBox())!;
      const start = { x: Math.round(box.x + box.width / 2), y: Math.round(box.y + box.height / 2) };
      await cdp.send("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [start] });
      await cdp.send("Input.dispatchTouchEvent", { type: "touchMove", touchPoints: [{ ...start, y: start.y + 18 }] });
      await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
      await expect.poll(async () => Number(await frame.getAttribute("y"))).toBeGreaterThan(96);
    }
    if (edit === "saved") {
      await save.click();
      await expect(page.getByText("Đã lưu · phiên bản 3")).toBeVisible();
    } else {
      state.document = { ...state.document, revision: 3, elements: state.document.elements.map(el =>
        el.kind === "image" ? { ...el, assetId } : el) };
      state.revisions.set(3, state.document);
    }
    Object.assign(job, { status: "succeeded", resultAssetId: assetId });
    if (edit === "saved") await page.getByRole("button", { name: "Thêm ảnh từ lịch sử" }).click();
    const preview = page.getByRole("img", { name: "Bản xem trước infographic", exact: true });
    await expect(preview.locator("image")).toHaveAttribute("data-asset-id", assetId, { timeout: 10000 });
    await expect(input).toHaveValue(title);
    if (edit !== "clean") await save.click();
    const rev = edit === "clean" ? 3 : 4;
    await expect(page.getByText("Đã lưu · phiên bản " + rev)).toBeVisible();
    expect(state.document.elements[1]).toMatchObject({ text: title });
    if (cdp) expect(state.document.elements[1].frame.y).toBeGreaterThan(96);
    expect(state.document.elements[0]).toMatchObject({ assetId });
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    await page.screenshot({ path: info.outputPath("editor.png"), fullPage: true });
    await page.getByRole("tab", { name: "Lịch sử & Xuất" }).click();
    await page.getByRole("button", { name: "Xem trước phiên bản r" + rev, exact: true }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.locator('[data-text-layer="title"] text')).toHaveAccessibleName(title);
    const waiting = page.waitForEvent("download");
    await dialog.getByRole("button", { name: "Xuất PNG (r" + rev + ")" }).click();
    const file = await waiting;
    await file.saveAs(info.outputPath("export.png"));
    const png = await readFile((await file.path())!);
    expect([png.readUInt32BE(16), png.readUInt32BE(20)]).toEqual([1080, 1440]);
  });
}

async function savedVersions(page: Page) {
  const title: TextElement = {
    kind: "text", id: "heading", role: "heading", text: initialTitle,
    frame: { x: 24, y: 20, width: 142, height: 52 },
    style: { fontSize: 22, fontWeight: "600", color: "#111111", textAlign: "center" },
    locks: { position: false, size: false, content: false },
  };
  const body: TextElement = {
    ...title, id: "body", role: "body", text: "Bản gốc",
    frame: { x: 55, y: 110, width: 190, height: 50 },
    style: { ...title.style, textAlign: "right", fontSize: 18 },
  };
  const versionOne: DocumentSpec = {
    documentId: artifactId, schemaVersion: 1, revision: 1,
    canvas: { width: 300, height: 220, backgroundColor: "#ffffff" },
    theme: { fontFamily: "Arial", primaryColor: "#126B5E" },
    elements: [title, body, { kind: "image", id: "empty-frame", frame: { x: 16, y: 165, width: 70, height: 40 },
      assetId: null, fit: "contain", altText: "", locks: title.locks }],
  };
  const state = { document: versionOne, revisions: new Map([[1, versionOne]]), invalidSnapshot: null as "revision" | "document" | null };
  const project = { id: projectId, name: "Bản đồ đô thị", createdAt: date, updatedAt: date };
  const artifact = () => ({ ...project, id: artifactId, projectId, name: "Thành phố đi bộ", prompt: "", revision: state.document.revision });
  const commit = (spec: DocumentSpec) => {
    state.document = { ...structuredClone(spec), revision: state.document.revision + 1 };
    state.revisions.set(state.document.revision, state.document);
    return state.document;
  };
  await page.route("**/api/v1/**", route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/auth/me") return route.fulfill({ json: { user: { id: projectId, displayName: "Editor", email: "editor@example.test" } } });
    if (path === `/api/v1/projects/${projectId}`) return route.fulfill({ json: { project } });
    if (path === `/api/v1/projects/${projectId}/artifacts`) return route.fulfill({ json: { items: [artifact()] } });
    if (path === api) return route.fulfill({ json: { artifact: artifact(), document: state.document } });
    if (path === `${api}/planning/workspace`) return route.fulfill({ json: { workspace: { projectId, artifactId, version: 0 }, articlePlanning: { enabled: false } } });
    if (path === `${api}/jobs/latest`) return route.fulfill({ json: { job: null } });
    if (path === `${api}/image-versions`) return route.fulfill({ json: { items: [], nextBefore: null } });
    if (path === "/api/v1/capabilities") return route.fulfill({ json: { providerMode: "mock", imageGeneration: { available: true, providerMode: "mock" } } });
    if (path === `${api}/document`) {
      if (request.method() === "PUT") {
        const { baseRevision, spec } = request.postDataJSON();
        expect(baseRevision).toBe(state.document.revision);
        return route.fulfill({ json: commit(spec) });
      }
      return route.fulfill({ json: state.document });
    }
    if (path === `${api}/versions`) {
      const items = [...state.revisions.keys()].reverse().map(revision => ({ revision, createdAt: date }));
      return route.fulfill({ json: { items, limit: 20, offset: 0 } });
    }
    if (path.startsWith(`${api}/versions/`)) {
      const revision = Number(path.split("/").at(-1));
      const snapshot = state.invalidSnapshot === "revision" ? { ...versionOne, revision: 99 }
        : state.invalidSnapshot === "document" ? { ...versionOne, documentId: projectId }
          : state.revisions.get(revision);
      return route.fulfill({ json: snapshot });
    }
    if (path === `${api}/restore`) {
      const { sourceRevision, baseRevision } = request.postDataJSON();
      expect(baseRevision).toBe(state.document.revision);
      return route.fulfill({ json: commit(state.revisions.get(sourceRevision)!) });
    }
    return route.fallback();
  });
  return state;
}

for (const [width, theme] of [[320, "light"], [390, "light"], [390, "dark"], [1440, "dark"]] as const) {
  test(`text layers, history and downloaded PNG match at ${width}px in ${theme}`, async ({ page, context, baseURL }, info) => {
    await context.addCookies([
      { name: "infocraft_locale", value: "vi", url: baseURL! },
      { name: "infocraft_theme", value: theme, url: baseURL! },
    ]);
    await page.setViewportSize({ width, height: 800 });
    await page.emulateMedia({ reducedMotion: "reduce" });
    const errors: string[] = [];
    page.on("pageerror", error => errors.push(error.message));
    page.on("console", message => {
      if (message.type() === "error" && /MISSING_MESSAGE|INVALID_MESSAGE|hydration|validateDOMNesting|same key/i.test(message.text())) errors.push(message.text());
    });
    const state = await savedVersions(page);
    await page.goto(url);
    await page.getByRole("button", { name: "Lớp chữ", exact: true }).click();
    await expect(page).toHaveURL(/\?mode=layers$/);
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    const preview = page.getByRole("img", { name: "Bản xem trước infographic", exact: true });
    const titleInput = page.getByLabel("Tiêu đề", { exact: true });
    const selectBody = page.getByRole("button", { name: "Văn bản 2", exact: true });
    const titleLines = (surface: typeof preview) => surface.locator('[data-text-layer="heading"] tspan');
    await expect(titleInput).toHaveValue(initialTitle);
    await titleInput.fill(longTitle);
    await expect(titleLines(preview).first()).toHaveText("Việt Nam có");
    const wrapped = await titleLines(preview).allTextContents();
    expect(wrapped.length).toBeGreaterThan(3);
    expect(wrapped.some(line => line.startsWith("Đi bộ"))).toBe(true);
    await selectBody.click();
    await page.getByLabel("Nội dung chữ", { exact: true }).fill(savedBody);
    await expect(preview.locator('[data-text-layer="body"] text')).toHaveAccessibleName(savedBody);
    await page.getByRole("button", { name: "Lưu", exact: true }).click();
    await expect(page.getByText("Đã lưu · phiên bản 2")).toBeVisible();
    expect(state.document.elements.map(element => element.kind === "text" ? element.text : null)).toEqual([longTitle, savedBody, null]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    await page.screenshot({ path: info.outputPath("canvas.png"), fullPage: true, style: "nextjs-portal{display:none}" });

    await page.getByRole("tab", { name: "Lịch sử & Xuất" }).click();
    const open = (revision: number) => page.getByRole("button", { name: `Xem trước phiên bản r${revision}`, exact: true }).click();
    const dialog = page.getByRole("dialog");
    async function exportPng(revision: number) {
      const waiting = page.waitForEvent("download");
      await dialog.getByRole("button", { name: `Xuất PNG (r${revision})` }).click();
      const download = await waiting;
      expect(download.suggestedFilename()).toBe(`${artifactId}-r${revision}.png`);
      expect(await download.failure()).toBeNull();
      const content = await readFile((await download.path())!);
      await download.saveAs(info.outputPath(`document-r${revision}.png`));
      return content;
    }

    await open(2);
    const snapshot = dialog.getByRole("img", { name: "Xem trước phiên bản r2" });
    await expect(titleLines(snapshot)).toHaveText(wrapped);
    await expect(snapshot.locator('[data-text-layer="body"] text')).toHaveAccessibleName(savedBody);
    await dialog.screenshot({ path: info.outputPath("history.png") });
    const saved = await exportPng(2);

    // Read the downloaded PNG, and ensure title ink stays inside its frame.
    const titleInk = await page.evaluate(async encoded => {
      const image = new Image();
      image.src = `data:image/png;base64,${encoded}`;
      await image.decode();
      const canvas = document.createElement("canvas");
      canvas.width = image.width;
      canvas.height = image.height;
      const context = canvas.getContext("2d")!;
      context.drawImage(image, 0, 0);
      const area = context.getImageData(0, 0, canvas.width, 100);
      let inside = 0, outside = 0;
      for (let y = 0; y < area.height; y++) for (let x = 0; x < area.width; x++) {
        if (area.data[(y * area.width + x) * 4] >= 200) continue;
        if (x >= 24 && x < 166 && y >= 20 && y < 72) inside++;
        else outside++;
      }
      const emptyFrame = Array.from(context.getImageData(16, 165, 70, 40).data).every(channel => channel === 255);
      return { inside, outside, emptyFrame, width: canvas.width, height: canvas.height };
    }, saved.toString("base64"));
    expect(titleInk).toMatchObject({ outside: 0, emptyFrame: true, width: 300, height: 220 });
    expect(titleInk.inside).toBeGreaterThan(200);

    await dialog.getByRole("button", { name: "Đóng xem trước", exact: true }).click();
    await page.getByRole("button", { name: "Tiêu đề 1", exact: true }).click();
    await titleInput.fill("Chữ chưa lưu");
    await page.getByRole("tab", { name: "Lịch sử & Xuất" }).click();
    state.invalidSnapshot = width === 390 ? "document" : "revision";
    await open(1);
    await expect(dialog.getByRole("alert")).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Xuất PNG (r1)" })).toBeDisabled();
    await dialog.getByRole("button", { name: "Đóng xem trước", exact: true }).click();
    state.invalidSnapshot = null;
    await open(1);
    const original = await exportPng(1);
    expect(original.equals(saved)).toBe(false);
    await dialog.getByRole("button", { name: "Khôi phục bản này (r1)" }).click();
    await dialog.getByRole("button", { name: "Khôi phục và thay thế" }).click();
    await expect(dialog).toHaveCount(0);
    await expect(titleInput).toHaveValue(initialTitle);
    await expect(page.getByText("Đã lưu · phiên bản 3")).toBeVisible();
    await open(3);
    expect((await exportPng(3)).equals(original)).toBe(true);
    await dialog.getByRole("button", { name: "Đóng xem trước", exact: true }).click();
    await page.getByRole("button", { name: "Thêm lớp chữ" }).click();
    const newInput = page.getByLabel("Nội dung chữ", { exact: true });
    await expect(newInput).toBeFocused();
    await newInput.fill("Lớp chữ mới");
    await page.getByRole("button", { name: "Lưu", exact: true }).click();
    await expect(page.getByText("Đã lưu · phiên bản 4")).toBeVisible();
    await page.reload();
    await expect(page.getByRole("img", { name: "Bản xem trước infographic" }).getByLabel("Lớp chữ mới")).toBeVisible();
    await page.getByRole("tab", { name: "Lịch sử & Xuất" }).click();
    await open(4);
    const historyPng = await exportPng(4);
    await dialog.getByRole("button", { name: "Đóng xem trước", exact: true }).click();
    await page.getByRole("button", { name: "Tạo nội dung", exact: true }).click();
    const waitingForStudioPng = page.waitForEvent("download");
    await page.getByRole("button", { name: "Xuất bố cục PNG", exact: true }).click();
    const studioDownload = await waitingForStudioPng;
    expect(await studioDownload.failure()).toBeNull();
    const studioPng = await readFile((await studioDownload.path())!);
    expect(studioPng.equals(historyPng)).toBe(true);
    expect(errors).toEqual([]);
  });
}
