import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { sessionIdentity } from "@/features/auth/session-identity";
import type { BatchCapability, BatchPage, GenerationBatch } from "./api";
import { GenerationBatchPanel } from "./GenerationBatchPanel";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const userId = "99999999-9999-4999-8999-999999999999";
const outlineId = "77777777-7777-4777-8777-777777777777";
const batchId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const outputs = ["bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2"];
const assets = ["cccccccc-cccc-4ccc-8ccc-ccccccccccc1", "cccccccc-cccc-4ccc-8ccc-ccccccccccc2"];
const planning = `/api/v1/projects/${projectId}/artifacts/${artifactId}/planning`;
const mock: BatchCapability = { enabled: true, providerMode: "mock", maxPages: 5, compilerVersion: "s4-r1" };
const outline = { id: outlineId, status: "approved", contentHash: "hash-1", pages: [{ id: "page-1", title: "Phân loại rác" }, { id: "page-2", title: "Điểm thu gom" }] };

function page(index: number, values: Partial<BatchPage> = {}): BatchPage {
  return {
    pageId: `page-${index + 1}`, index, title: outline.pages[index].title, outputArtifactId: outputs[index], targetId: "page-image",
    baseRevision: 2, prompt: "prompt", promptHash: "0".repeat(64), attempt: 0, maxAttempts: 3, idempotencyKey: null,
    imageJobId: null, assetId: null, state: "pending", error: null, application: "none", appliedRevision: null, ...values,
  };
}
function batchOf(status: GenerationBatch["status"], pages: BatchPage[], values: Partial<GenerationBatch> = {}): GenerationBatch {
  return {
    id: batchId, projectId, artifactId, approvedOutlineId: outlineId, contentHash: "hash-1", baseWorkspaceVersion: 6,
    compilerVersion: "s4-r1", providerMode: "mock", status, idempotencyKey: "dddddddd-dddd-4ddd-8ddd-dddddddddddd",
    createdAt: "2026-11-13T00:00:00Z", updatedAt: "2026-11-13T00:00:00Z", pages, ...values,
  };
}
const ready = (index: number, values: Partial<BatchPage> = {}) => page(index, { state: "succeeded", attempt: 1, assetId: assets[index], ...values });
const failure = (code: string, retryable = true) => ({ code, message: "failed", retryable });
const problem = (status: number, code: string) => Response.json({ error: { code, message: code } }, { status });
const latestPath = `${planning}/generation-batches?limit=1`;
const outlinePath = `${planning}/outlines/${outlineId}`;
const pendingKey = `infocraft:batch-start:${userId}:${projectId}:${artifactId}`;

type Call = { method: string; path: string; body: Record<string, unknown> | undefined };
type Server = { batch: GenerationBatch | null; calls: Call[]; handle?: (call: Call) => Response | Promise<Response> | undefined };

async function setup(server: Partial<Server> & { capability?: BatchCapability; approvedOutlineId?: string | null; disabled?: boolean } = {}) {
  const state: Server = { batch: server.batch ?? null, calls: [], handle: server.handle };
  const changed = vi.fn();
  vi.stubGlobal("fetch", async (url: RequestInfo | URL, options?: RequestInit) => {
    const call: Call = {
      method: options?.method ?? "GET", path: String(url).replace(/^https?:\/\/[^/]+/, ""),
      body: typeof options?.body === "string" ? JSON.parse(options.body) : undefined,
    };
    state.calls.push(call);
    const custom = await state.handle?.(call);
    if (custom) return custom;
    if (call.path === latestPath) return Response.json({ items: state.batch ? [state.batch] : [] });
    if (call.path === outlinePath) return Response.json({ outline });
    if (call.path === `${planning}/generation-batches/${batchId}`) return Response.json({ batch: state.batch });
    return problem(404, "not_found");
  });
  await act(async () => {
    render(<GenerationBatchPanel projectId={projectId} artifactId={artifactId} userId={userId}
      capability={server.capability ?? mock} approvedOutlineId={server.approvedOutlineId === undefined ? outlineId : server.approvedOutlineId}
      workspaceVersion={6} disabled={server.disabled ?? false} onArtifactsChanged={changed} />);
  });
  return { state, changed, posts: () => state.calls.filter(call => call.method === "POST") };
}
const flush = async (ms = 0) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const click = async (name: string | RegExp, scope: { getByRole: typeof screen.getByRole } = screen) => {
  fireEvent.click(scope.getByRole("button", { name }));
  await flush();
};

beforeEach(() => { vi.useFakeTimers(); sessionStorage.clear(); sessionIdentity.begin(userId); });
afterEach(() => { cleanup(); sessionIdentity.invalidate(); vi.useRealTimers(); vi.unstubAllGlobals(); });

it.each([outlinePath, latestPath])("recovers a failed initial read at %s without starting a batch", async failedPath => {
  let attempts = 0;
  const view = await setup({
    handle: call => call.path === failedPath && ++attempts === 1 ? problem(503, "planning_unavailable") : undefined,
  });
  expect(screen.getByRole("alert").textContent).toContain("Không tải được thông tin tạo ảnh.");
  expect(screen.queryByRole("button", { name: "Tạo 2 ảnh" })).toBeNull();

  await click("Thử tải lại");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.getByRole("button", { name: "Tạo 2 ảnh" })).toHaveProperty("disabled", false);
  expect(view.posts()).toHaveLength(0);
});

it("recognizes a previously accepted start even when the outline read fails", async () => {
  const running = batchOf("running", [page(0), page(1)]);
  sessionStorage.setItem(pendingKey, JSON.stringify({
    idempotencyKey: running.idempotencyKey, approvedOutlineId: outlineId, contentHash: outline.contentHash, baseWorkspaceVersion: 6,
  }));
  const view = await setup({
    batch: running,
    handle: call => call.path === outlinePath ? problem(503, "planning_unavailable") : undefined,
  });
  expect(screen.getByRole("button", { name: "Tạm dừng" })).toBeTruthy();
  expect(screen.getByRole("alert").textContent).toContain("Không tải được thông tin tạo ảnh.");
  expect(sessionStorage.getItem(pendingKey)).toBeNull();
  expect(view.posts()).toHaveLength(0);
});

it("keeps the original request when the latest batch could not be checked", async () => {
  const running = batchOf("running", [page(0), page(1)]);
  const request = { idempotencyKey: running.idempotencyKey, approvedOutlineId: outlineId, contentHash: outline.contentHash, baseWorkspaceVersion: 6 };
  sessionStorage.setItem(pendingKey, JSON.stringify(request));
  const view = await setup({
    handle: call => {
      if (call.path === latestPath) return problem(503, "planning_unavailable");
      if (call.method === "POST") return Response.json({ batch: running }, { status: 202 });
    },
  });
  await click("Thử tải lại");
  expect(view.posts()).toHaveLength(0);
  expect(JSON.parse(sessionStorage.getItem(pendingKey)!)).toEqual(request);
  await click("Thử lại yêu cầu tạo ảnh");
  expect(view.posts()).toHaveLength(1);
  expect(view.posts()[0].body).toEqual(request);
});

it("keeps a newer batch result if a retry finishes with an older snapshot", async () => {
  const paused = batchOf("paused", [page(0), page(1)]);
  let finishLatest!: (response: Response) => void;
  const latest = new Promise<Response>(resolve => { finishLatest = resolve; });
  let outlineReads = 0;
  let latestReads = 0;
  await setup({
    batch: paused,
    handle: call => {
      if (call.path === outlinePath && ++outlineReads === 1) return problem(503, "planning_unavailable");
      if (call.path === latestPath && ++latestReads === 2) return latest;
      if (call.method === "POST") return Response.json({ batch: { ...paused, status: "running" } });
    },
  });
  await click("Thử tải lại");
  await click("Tiếp tục");
  expect(screen.getByRole("button", { name: "Tạm dừng" })).toBeTruthy();
  finishLatest(Response.json({ items: [paused] }));
  await flush();
  expect(screen.getByRole("button", { name: "Tạm dừng" })).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

it("switches to a newer batch from another tab after polling finishes the previous batch", async () => {
  const running = batchOf("running", [page(0), page(1)]);
  const completed = batchOf("completed", [ready(0), ready(1)]);
  const newer = batchOf("running", [page(0)], {
    id: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", createdAt: "2026-11-14T00:00:00Z",
  });
  const latest = Promise.withResolvers<Response>();
  let latestReads = 0;
  let outlineReads = 0;
  const view = await setup({
    batch: running,
    handle: call => {
      if (call.path === outlinePath && ++outlineReads === 1) return problem(503, "planning_unavailable");
      if (call.path === latestPath && ++latestReads === 2) return latest.promise;
      if (call.path.endsWith(batchId)) return Response.json({ batch: completed });
      if (call.path.endsWith(newer.id)) return Response.json({ batch: newer });
    },
  });
  await click("Thử tải lại");
  await flush(2_000);
  expect(screen.getByText("Đã tạo 2/2 ảnh")).toBeTruthy();

  latest.resolve(Response.json({ items: [newer] }));
  await flush();
  expect(screen.getByText("Đã tạo 0/1 ảnh")).toBeTruthy();
  await flush(2_000);
  expect(view.state.calls.filter(call => call.path.endsWith(newer.id))).toHaveLength(1);
});

it("keeps a newer batch when the previous batch's manual status read finishes late", async () => {
  const current = batchOf("running", [page(0), page(1)]);
  const newer = batchOf("running", [page(0)], {
    id: "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", createdAt: "2026-11-14T00:00:00Z",
  });
  const latest = Promise.withResolvers<Response>();
  const oldStatus = Promise.withResolvers<Response>();
  let outlineReads = 0;
  let latestReads = 0;
  await setup({ batch: current, handle: call => {
    if (call.path === outlinePath && ++outlineReads === 1) return problem(503, "planning_unavailable");
    if (call.path === latestPath && ++latestReads === 2) return latest.promise;
    if (call.path.endsWith(batchId)) return oldStatus.promise;
  } });
  await click("Thử tải lại");
  await click("Kiểm tra trạng thái");
  latest.resolve(Response.json({ items: [newer] }));
  await flush();
  expect(screen.getByText("Đã tạo 0/1 ảnh")).toBeTruthy();

  oldStatus.resolve(Response.json({ batch: current }));
  await flush();
  expect(screen.getByText("Đã tạo 0/1 ảnh")).toBeTruthy();
  expect(screen.queryByText("Đã tạo 0/2 ảnh")).toBeNull();
});

it("replays an unconfirmed page retry with the original control payload", async () => {
  const paused = batchOf("paused", [page(0, { state: "failed", attempt: 1 }), page(1)]);
  const running = batchOf("running", [page(0, { state: "pending", attempt: 1 }), page(1)]);
  let submissions = 0;
  const view = await setup({ batch: paused, handle: call => {
    if (call.method === "POST") return ++submissions === 1
      ? Promise.reject(new TypeError("control response lost"))
      : Response.json({ batch: running });
    if (call.path.endsWith(batchId)) return problem(503, "planning_unavailable");
  } });
  await click("Thử lại trang này");
  await click("Thử lại trang này");
  expect(view.posts()).toHaveLength(2);
  expect(view.posts()[1].body).toEqual(view.posts()[0].body);
  expect(screen.getByRole("button", { name: "Tạm dừng" })).toBeTruthy();
});

it.each([latestPath, outlinePath])("offers sign-in when bootstrap receives a current 401 at %s", async failedPath => {
  await setup({ handle: call => call.path === failedPath ? problem(401, "unauthenticated") : undefined });
  expect(screen.getByRole("alert").textContent).toContain("Phiên đăng nhập đã hết hạn");
  expect(screen.queryByRole("button", { name: "Thử tải lại" })).toBeNull();
  const login = screen.getByRole("link", { name: "Đăng nhập lại" });
  expect(login.getAttribute("href")).toBe(`/login?next=${encodeURIComponent(`/projects/${projectId}/artifacts/${artifactId}?mode=analysis`)}`);
});

it("ignores a late bootstrap 401 once the same account has been verified in a new session", async () => {
  const latest = Promise.withResolvers<Response>();
  let reads = 0;
  await setup({ handle: call => call.path === latestPath && ++reads === 1 ? latest.promise : undefined });
  await act(async () => {
    sessionIdentity.invalidate();
    sessionIdentity.verify(userId, sessionIdentity.getSnapshot().epoch);
  });
  await flush();
  expect(reads).toBe(2);
  expect(screen.getByRole("button", { name: "Tạo 2 ảnh" })).toHaveProperty("disabled", false);
  latest.resolve(problem(401, "unauthenticated"));
  await flush();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.queryByRole("link", { name: "Đăng nhập lại" })).toBeNull();
});

it.each([false, true])("restores retry focus only if the user stayed there (moved: %s)", async moved => {
  const latest = Promise.withResolvers<Response>();
  let attempts = 0;
  await setup({
    handle: call => call.path === latestPath ? (++attempts === 1 ? problem(503, "planning_unavailable") : latest.promise) : undefined,
  });
  const retry = screen.getByRole("button", { name: "Thử tải lại" });
  const other = document.createElement("button");
  document.body.append(other);
  try {
    retry.focus();
    await click("Thử tải lại");
    expect(document.activeElement).toBe(retry);
    if (moved) other.focus();
    latest.resolve(Response.json({ items: [] }));
    await flush();
    expect(document.activeElement).toBe(moved ? other : screen.getByRole("heading", { level: 3 }));
  } finally {
    other.remove();
  }
});

it("S4-07-T01: starting needs an explicit confirmation that states artifacts, provider mode and output", async () => {
  const view = await setup({
    handle: call => {
      if (call.method !== "POST") return undefined;
      view.state.batch = batchOf("running", [page(0), page(1)]);
      return Response.json({ batch: view.state.batch }, { status: 202 });
    },
  });
  expect(screen.getByText("Dàn ý đã duyệt gồm 2 trang.")).toBeTruthy();
  await click("Tạo 2 ảnh");
  const dialog = within(screen.getByRole("dialog", { name: "Tạo 2 ảnh từ dàn ý đã duyệt?" }));
  expect(dialog.getByText(/tạo 2 thiết kế mới/)).toBeTruthy();
  expect(dialog.getByText(/Chế độ mô phỏng: ảnh là ảnh mẫu/)).toBeTruthy();
  expect(dialog.getByText(/ảnh raster/)).toBeTruthy();
  expect(dialog.getByText("Thiết kế chứa dàn ý được giữ nguyên.")).toBeTruthy();
  expect(view.posts()).toHaveLength(0);
  await click("Hủy", dialog);
  expect(view.posts()).toHaveLength(0);

  await click("Tạo 2 ảnh");
  await click("Tạo 2 ảnh", within(screen.getByRole("dialog")));
  expect(view.posts()).toHaveLength(1);
  expect(view.posts()[0]).toMatchObject({
    path: `${planning}/generation-batches`,
    body: { approvedOutlineId: outlineId, contentHash: "hash-1", baseWorkspaceVersion: 6 },
  });
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByText("Đã tạo 0/2 ảnh")).toBeTruthy();
  expect(view.changed).toHaveBeenCalledTimes(1);
  // The batch is only read while it runs; nothing is submitted again.
  view.state.batch = batchOf("completed", [ready(0), ready(1)]);
  await flush(2_000);
  expect(screen.getByText("Đã tạo 2/2 ảnh")).toBeTruthy();
  expect(screen.getAllByRole("img").map(image => image.getAttribute("src"))).toEqual(assets.map(id => `/api/v1/assets/${id}`));
  await flush(10_000);
  expect(view.posts()).toHaveLength(1);
  expect(view.state.calls.filter(call => call.path === `${planning}/generation-batches/${batchId}`)).toHaveLength(1);
});

it("S4-07-T04: a lost start response is retried with the identical request, also after a reload", async () => {
  let lose = true;
  const view = await setup({
    handle: call => {
      if (call.method !== "POST") return undefined;
      if (lose) return Promise.reject(new TypeError("network"));
      view.state.batch = batchOf("running", [page(0), page(1)]);
      return Response.json({ batch: view.state.batch }, { status: 202 });
    },
  });
  await click("Tạo 2 ảnh");
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Tạo 2 ảnh" }));
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: /Tạo 2 ảnh|Đang gửi/ }));
  await flush();
  expect(view.posts()).toHaveLength(1);
  expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toContain("Chưa xác nhận được kết quả");

  cleanup();
  const reloaded = await setup({ handle: view.state.handle });
  expect(screen.getByText(/Thử lại sẽ gửi đúng yêu cầu đó/)).toBeTruthy();
  lose = false;
  await click("Thử lại yêu cầu tạo ảnh");
  expect(reloaded.posts()).toHaveLength(1);
  expect(reloaded.posts()[0].body).toEqual(view.posts()[0].body);
  expect(screen.getByText("Đã tạo 0/2 ảnh")).toBeTruthy();
  expect(sessionStorage.length).toBe(0);
});

it("S4-07-T07: only the failed page offers a retry and the control names that page", async () => {
  const failed = batchOf("needs_attention", [ready(0), page(1, { state: "failed", attempt: 1, error: failure("provider_timeout") })]);
  const view = await setup({
    batch: failed,
    handle: call => {
      if (call.method !== "POST") return undefined;
      view.state.batch = batchOf("running", [ready(0), page(1, { attempt: 1 })]);
      return Response.json({ batch: view.state.batch });
    },
  });
  expect(screen.getByText("Đã tạo 1/2 ảnh")).toBeTruthy();
  expect(screen.getByText("Cần bạn xử lý")).toBeTruthy();
  expect(screen.getByText("Nhà cung cấp không phản hồi kịp. Bạn có thể thử lại.")).toBeTruthy();
  expect(screen.getAllByRole("button", { name: "Thử lại trang này" })).toHaveLength(1);
  await click("Thử lại trang này");
  expect(view.posts()).toHaveLength(1);
  expect(view.posts()[0]).toMatchObject({ path: `${planning}/generation-batches/${batchId}/controls`, body: { action: "retry_page", pageId: "page-2" } });
  expect(screen.getByText("Đang tạo")).toBeTruthy();
  expect(screen.getAllByRole("img")).toHaveLength(1);
});

it("S4-07-T08: an unknown outcome offers no retry or resume, and ending the run warns about charges", async () => {
  const unknown = batchOf("needs_attention", [page(0, { state: "unknown", attempt: 1, error: failure("provider_outcome_unknown", false) }), page(1)], { providerMode: "real" });
  const view = await setup({
    batch: unknown, capability: { ...mock, providerMode: "real" },
    handle: call => {
      if (call.method !== "POST") return undefined;
      view.state.batch = batchOf("abandoned", [unknown.pages[0], page(1, { state: "cancelled" })], { providerMode: "real" });
      return Response.json({ batch: view.state.batch });
    },
  });
  expect(screen.getByText("Nhà cung cấp thật")).toBeTruthy();
  expect(screen.getByText(/không được tự tạo lại/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Thử lại trang này" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Tiếp tục" })).toBeNull();
  expect(screen.queryByRole("button", { name: /Tạo 2 ảnh|Tạo lại/ })).toBeNull();
  await click("Kiểm tra trạng thái");
  await flush(10_000);
  expect(view.posts()).toHaveLength(0);

  await click("Kết thúc lần tạo này");
  const dialog = within(screen.getByRole("dialog", { name: "Kết thúc lần tạo này?" }));
  expect(dialog.getByText(/vẫn có thể hoàn tất và phát sinh phí/)).toBeTruthy();
  expect(view.posts()).toHaveLength(0);
  await click("Kết thúc", dialog);
  expect(view.posts()).toHaveLength(1);
  expect(view.posts()[0].body).toMatchObject({ action: "abandon", pageId: null });
  expect(screen.getByText("Đã kết thúc")).toBeTruthy();
  expect(screen.getByText("Đã hủy trước khi tạo")).toBeTruthy();
  // Starting again is a separate confirmed action.
  await click("Tạo lại từ dàn ý đã duyệt");
  expect(within(screen.getByRole("dialog")).getByText(/Nhà cung cấp thật: mỗi ảnh có thể phát sinh phí/)).toBeTruthy();
  expect(view.posts()).toHaveLength(1);
});

it("S4-07-T09: an image is saved once, only after confirmation, with the current revision", async () => {
  const finished = batchOf("completed", [ready(0), ready(1)]);
  let release: (response: Response) => void = () => {};
  const view = await setup({
    batch: finished,
    handle: call => {
      if (call.path === `/api/v1/projects/${projectId}/artifacts/${outputs[0]}`) return Response.json({ artifact: { id: outputs[0], revision: 4 }, document: {} });
      if (call.method !== "POST") return undefined;
      return new Promise<Response>(resolve => { release = resolve; });
    },
  });
  await click("Lưu ảnh vào thiết kế", within(screen.getAllByRole("listitem")[0]));
  expect(screen.getByRole("dialog", { name: "Lưu ảnh vào thiết kế?" }).textContent).toContain("Phân loại rác");
  expect(view.posts()).toHaveLength(0);
  const confirm = within(screen.getByRole("dialog")).getByRole("button", { name: "Lưu ảnh" });
  fireEvent.click(confirm);
  fireEvent.click(confirm);
  await flush();
  expect(view.posts()).toHaveLength(1);
  expect(view.posts()[0]).toMatchObject({ path: `${planning}/generation-batches/${batchId}/pages/page-1/apply`, body: { baseRevision: 4 } });
  expect(view.changed).not.toHaveBeenCalled();
  view.state.batch = batchOf("completed", [ready(0, { application: "applied", appliedRevision: 5 }), ready(1)]);
  await act(async () => { release(Response.json({ batch: view.state.batch, document: {} })); });
  await flush();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByText("Đã lưu vào thiết kế")).toBeTruthy();
  expect(screen.getAllByRole("button", { name: "Lưu ảnh vào thiết kế" })).toHaveLength(1);
  expect(view.changed).toHaveBeenCalledTimes(1);
});

it("S4-07-T10: a rejected or unconfirmed save keeps the image and the dialog, and a retry reuses the request key", async () => {
  const finished = batchOf("completed", [ready(0)]);
  const answers: (() => Response | Promise<Response>)[] = [
    () => problem(409, "revision_conflict"),
    () => Promise.reject(new TypeError("network")),
    () => Response.json({ batch: batchOf("completed", [ready(0, { application: "applied", appliedRevision: 6 })]), document: {} }),
  ];
  let revision = 4;
  const view = await setup({
    batch: finished,
    handle: call => {
      if (call.path === `/api/v1/projects/${projectId}/artifacts/${outputs[0]}`) {
        return Response.json({ artifact: { id: outputs[0], revision: ++revision }, document: {} });
      }
      return call.method === "POST" ? answers.shift()!() : undefined;
    },
  });
  await click("Lưu ảnh vào thiết kế");
  await click("Lưu ảnh", within(screen.getByRole("dialog")));
  let dialog = within(screen.getByRole("dialog"));
  expect(dialog.getByRole("alert").textContent).toContain("Ảnh vẫn được giữ");
  expect(screen.getAllByRole("img", { hidden: true })).toHaveLength(1);
  await click("Thử lưu lại", dialog);
  dialog = within(screen.getByRole("dialog"));
  expect(dialog.getByRole("alert").textContent).toContain("Chưa xác nhận được kết quả");
  await click("Thử lưu lại", dialog);
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByText("Đã lưu vào thiết kế")).toBeTruthy();
  const keys = view.posts().map(call => call.body?.idempotencyKey);
  expect(keys).toHaveLength(3);
  // The conflict was a definite answer; the unconfirmed attempt is repeated with its own key.
  expect(keys[1]).not.toBe(keys[0]);
  expect(keys[2]).toBe(keys[1]);
  expect(view.posts().map(call => call.body?.baseRevision)).toEqual([5, 6, 6]);
});

it("S4-07-T10: a deleted output artifact is reported without any write", async () => {
  const view = await setup({ batch: batchOf("completed", [ready(0)]) });
  await click("Lưu ảnh vào thiết kế");
  await click("Lưu ảnh", within(screen.getByRole("dialog")));
  expect(within(screen.getByRole("dialog")).getByRole("alert").textContent).toContain("hệ thống không tự tạo lại thiết kế");
  expect(view.posts()).toHaveLength(0);
});

it("S4-07-T11: a response that arrives after the panel is gone changes nothing", async () => {
  let release: (response: Response) => void = () => {};
  const view = await setup({
    batch: batchOf("running", [page(0, { state: "generating", attempt: 1 })]),
    handle: call => call.method === "POST" ? new Promise<Response>(resolve => { release = resolve; }) : undefined,
  });
  await click("Tạm dừng");
  cleanup();
  await act(async () => { release(Response.json({ batch: batchOf("paused", [page(0)]) })); });
  await flush(10_000);
  expect(view.posts()).toHaveLength(1);
  expect(view.state.calls.filter(call => call.method === "GET" && call.path.endsWith(batchId))).toHaveLength(0);
  expect(screen.queryByText("Đã tạm dừng")).toBeNull();
});

it("S4-07-T12: unavailable generation cannot be started and a batch of an earlier outline is labelled", async () => {
  const view = await setup({ capability: { ...mock, enabled: false, providerMode: "unavailable" } });
  expect(screen.getByText("Tính năng tạo ảnh từ dàn ý hiện chưa khả dụng.")).toBeTruthy();
  expect((screen.getByRole("button", { name: "Tạo 2 ảnh" }) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.queryByText("Chế độ mô phỏng")).toBeNull();
  expect(view.posts()).toHaveLength(0);

  cleanup();
  await setup({ approvedOutlineId: null });
  expect(screen.queryByRole("heading", { name: "Tạo ảnh từ dàn ý đã duyệt" })).toBeNull();

  cleanup();
  await setup({ approvedOutlineId: null, batch: batchOf("completed", [ready(0)]) });
  expect(screen.getByText(/dùng một bản dàn ý cũ/)).toBeTruthy();
  expect(screen.getByText("Hãy duyệt dàn ý trước khi tạo ảnh.")).toBeTruthy();
  expect((screen.getByRole("button", { name: "Tạo lại từ dàn ý đã duyệt" }) as HTMLButtonElement).disabled).toBe(true);
  expect(screen.getByRole("link", { name: "Mở thiết kế" }).getAttribute("href")).toBe(`/projects/${projectId}/artifacts/${outputs[0]}`);

  cleanup();
  await setup({ disabled: true });
  expect((screen.getByRole("button", { name: "Tạo 2 ảnh" }) as HTMLButtonElement).disabled).toBe(true);
});

const credentialsPath = "/api/v1/me/image-credentials";
const personalOnly: BatchCapability = { ...mock, providerMode: "unavailable", byokProviders: ["openai"] };
const personal = { source: "user", provider: "openai", credentialId: "key-one" } as const;
const keys = () => Response.json({ credentials: [
  { provider: "openai", id: personal.credentialId, status: "active", label: "Đồ án" },
  { provider: "openai", id: "old", status: "revoked", label: "Cũ" },
  { provider: "gemini", id: "other", status: "active", label: "Khác" },
] });

const quotesPath = "/api/v1/billing/quotes";
const startPath = `${planning}/generation-batches`;
function billingReply(call: Call, available = 2000) {
  const billing = { paymentEnvironment: "sandbox", spendingEnabled: true, topupsEnabled: true };
  if (call.path === "/api/v1/capabilities") return Response.json({
    providerMode: "real", imageGeneration: { providerMode: "real", available: true }, billing,
  });
  if (call.path === "/api/v1/billing/account") return Response.json({
    ...billing, available, held: 0, minTopupVnd: 10000, maxTopupVnd: 5000000,
  });
  if (call.path === quotesPath) return Response.json({
    projectId, operation: "batch", quoteToken: call.body?.styleId ? "styled-token" : "outline-token",
    totalCredits: 900, units: 2, model: "gpt-image-2", size: "1024x1024", quality: "low",
    priceVersion: "test", pricingAsOf: new Date().toISOString(), expiresAt: new Date(Date.now() + 300000).toISOString(),
    lines: [400, 500].map((credits, i) => ({
      index: i + 1, credits, baseVnd: 400, referenceCount: 0, promptTokensEstimated: 50,
      editSurchargeVnd: 0, promptSurchargeVnd: credits - 400,
    })),
  });
}

it("quotes the approved outline and current style, then recovers by key without persisting the token", async () => {
  const view = await setup({
    capability: { ...mock, providerMode: "real", styles: [
      { id: "ink", vi: "Mực", en: "Ink", group: 1, recommendedLayout: "free" },
    ] },
    handle: call => {
      if (call.path === startPath) throw new TypeError("response lost");
      return billingReply(call);
    },
  });
  await click("Tạo 2 ảnh");
  const sheet = within(screen.getByRole("dialog"));
  await flush(1000);
  const input = { approvedOutlineId: outlineId, contentHash: outline.contentHash, baseWorkspaceVersion: 6 };
  const request = { projectId, artifactId, operation: "batch", ...input };
  expect(view.posts().map(call => call.body)).toEqual([request]);
  await click("Mực", sheet);
  expect(sheet.getByRole("button", { name: /Tạo 2 ảnh/ })).toHaveProperty("disabled", true);
  await flush(1000);
  expect(view.posts()[1].body).toEqual({ ...request, styleId: "ink" });
  await click(/Tạo 2 ảnh.*900/, sheet);
  const submitted = view.posts()[2];
  const replay = { ...input, styleId: "ink", idempotencyKey: submitted.body?.idempotencyKey };
  expect(submitted.path).toBe(startPath);
  expect(submitted.body).toEqual({ ...replay, quoteToken: "styled-token" });
  expect(JSON.parse(sessionStorage.getItem(pendingKey)!)).toEqual(replay);
  await click("Tạo 2 ảnh", sheet);
  expect(view.posts()[3].body).toEqual(replay);
});

it("blocks an unaffordable first page but never asks for credit on personal API jobs", async () => {
  const view = await setup({
    capability: { ...personalOnly, providerMode: "real" },
    handle: call => {
      if (call.path === credentialsPath) return keys();
      if (call.path === startPath) return Response.json({ batch: batchOf("running", [page(0), page(1)], {
        providerMode: "real", imageBilling: personal, idempotencyKey: String(call.body?.idempotencyKey),
      }) });
      return billingReply(call, 100);
    },
  });
  await click("Tạo 2 ảnh");
  await flush(1000);
  const sheet = within(screen.getByRole("dialog"));
  expect(sheet.getByRole("button", { name: /Tạo 2 ảnh/ })).toHaveProperty("disabled", true);
  fireEvent.change(sheet.getByRole("combobox", { name: "Nguồn phí" }), { target: { value: "openai" } });
  fireEvent.change(sheet.getByRole("combobox", { name: "Khóa cá nhân" }), { target: { value: personal.credentialId } });
  await flush(1000);
  await click("Tạo 2 ảnh", sheet);
  expect(view.posts().map(call => call.path)).toEqual([quotesPath, startPath]);
  expect(view.posts()[1].body?.imageBilling).toEqual(personal);
  expect(view.posts()[1].body).not.toHaveProperty("quoteToken");
});

it("keeps a personal-only batch request and its key through reload and disabled admissions", async () => {
  const first = await setup({ capability: personalOnly, handle: call => {
    if (call.path === credentialsPath) return keys();
    if (call.method === "POST") throw new TypeError("response lost");
  } });
  await click("Tạo 2 ảnh");
  const sheet = within(screen.getByRole("dialog"));
  expect(sheet.getByRole("combobox", { name: "Nguồn phí" }).textContent).toBe("OpenAI API");
  expect(sheet.getByRole("button", { name: "Tạo 2 ảnh" })).toHaveProperty("disabled", true);
  expect(sheet.queryByText(/ảnh là ảnh mẫu/)).toBeNull();
  const credential = sheet.getByRole("combobox", { name: "Khóa cá nhân" });
  expect(credential.textContent).toBe("Chọn một khóaĐồ án");
  fireEvent.change(credential, { target: { value: personal.credentialId } });
  await click("Tạo 2 ảnh", sheet);
  const request = first.posts()[0].body;
  expect(request?.imageBilling).toEqual(personal);
  expect(sheet.queryByRole("combobox")).toBeNull();
  expect(sheet.getByText("Nguồn phí đã chọn: Khóa cá nhân · OpenAI API")).toBeTruthy();
  expect(JSON.parse(sessionStorage.getItem(pendingKey)!)).toEqual(request);
  cleanup();
  // Unknown fields in persisted JSON must not be sent to the API.
  sessionStorage.setItem(pendingKey, JSON.stringify({ ...request, extra: "unexpected", imageBilling: { ...personal, apiKey: "never" } }));
  const second = await setup({ capability: { ...mock, providerMode: "unavailable", enabled: false }, handle: call => {
    if (call.method === "POST") return Response.json({ batch: batchOf("running", [page(0), page(1)], {
      providerMode: "real", imageBilling: personal, idempotencyKey: String(request?.idempotencyKey),
    }) });
  } });
  await click("Thử lại yêu cầu tạo ảnh");
  expect(second.posts().map(call => call.body)).toEqual([request]);
  expect(second.state.calls.some(call => call.path === credentialsPath)).toBe(false);
  expect(screen.getByText("Nguồn phí đã chọn: Khóa cá nhân · OpenAI API")).toBeTruthy();
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(sessionStorage.getItem(pendingKey)).toBeNull();
});

it("does not downgrade malformed personal requests to a platform replay", async () => {
  sessionStorage.setItem(pendingKey, JSON.stringify({
    idempotencyKey: batchId, approvedOutlineId: outlineId, contentHash: "hash", baseWorkspaceVersion: 6,
    imageBilling: { source: "user", provider: "openai" },
  }));
  const view = await setup();
  expect(screen.queryByRole("button", { name: "Thử lại yêu cầu tạo ảnh" })).toBeNull();
  expect(view.posts()).toHaveLength(0);
  await click("Tạo 2 ảnh");
  expect(screen.queryByRole("combobox")).toBeNull();
  expect(view.posts()).toHaveLength(0);
});

it("never falls back on a revoked key, and does not render provider detail or retry the revoked page", async () => {
  const view = await setup({ capability: { ...personalOnly, providerMode: "real" }, handle: call => {
    if (call.path === credentialsPath) return keys();
    if (call.method === "POST") return problem(404, "image_credential_not_found");
  } });
  await click("Tạo 2 ảnh");
  const sheet = within(screen.getByRole("dialog"));
  const source = sheet.getByRole("combobox", { name: "Nguồn phí" });
  fireEvent.change(source, { target: { value: "openai" } });
  fireEvent.change(sheet.getByRole("combobox", { name: "Khóa cá nhân" }), { target: { value: personal.credentialId } });
  await click("Tạo 2 ảnh", sheet);
  expect(view.posts()[0].body?.imageBilling).toEqual(personal);
  expect(sheet.getByRole("alert").textContent).toContain("Khóa cá nhân không còn dùng được");
  expect(sheet.getByRole("combobox", { name: "Nguồn phí" })).toHaveProperty("value", "openai");
  expect(sheet.getByRole("button", { name: "Tạo 2 ảnh" })).toHaveProperty("disabled", true);
  expect(sheet.getByRole("button", { name: "Tải lại danh sách khóa" })).toBeTruthy();
  expect(sessionStorage.getItem(pendingKey)).toBeNull();
  cleanup();
  const failed = page(1, { state: "failed", attempt: 1,
    error: { ...failure("image_credential_not_found", false), message: "private server detail" } });
  await setup({ batch: batchOf("needs_attention", [ready(0), failed], { providerMode: "real", imageBilling: personal }) });
  expect(screen.getByText(/không tự chuyển sang khóa khác/)).toBeTruthy();
  expect(screen.queryByText(/private server detail/)).toBeNull();
  expect(screen.queryByRole("button", { name: "Thử lại trang này" })).toBeNull();
  expect(screen.getByRole("button", { name: "Lưu ảnh vào thiết kế" })).toBeTruthy();
});

it("unlocks a definitive admission rejection, but keeps an uncertain personal replay frozen", async () => {
  let attempts = 0;
  const view = await setup({ capability: { ...mock, byokProviders: ["openai"] }, handle: call => {
    if (call.path === credentialsPath) return keys();
    if (call.method !== "POST") return;
    if (++attempts === 2) return Response.json({ batch: batchOf("running", [page(0), page(1)]) });
    return problem(503, "generation_unavailable");
  } });
  await click("Tạo 2 ảnh");
  const sheet = within(screen.getByRole("dialog"));
  await click("Tạo 2 ảnh", sheet);
  expect(view.posts()[0].body).not.toHaveProperty("imageBilling");
  expect(sessionStorage.getItem(pendingKey)).toBeNull();
  fireEvent.change(sheet.getByRole("combobox", { name: "Nguồn phí" }), { target: { value: "openai" } });
  fireEvent.change(sheet.getByRole("combobox", { name: "Khóa cá nhân" }), { target: { value: personal.credentialId } });
  await click("Tạo 2 ảnh", sheet);
  // A response missing the personal binding must not be presented as a platform success.
  expect(sheet.getByRole("alert").textContent).toContain("Chưa xác nhận được kết quả");
  expect(sheet.queryByRole("combobox")).toBeNull();
  await click("Tạo 2 ảnh", sheet);
  expect(view.posts()[2].body).toEqual(view.posts()[1].body);
  expect(JSON.parse(sessionStorage.getItem(pendingKey)!)).toEqual(view.posts()[1].body);
});

it.each(["gpti2", "openai", "gemini"] as const)("confirms the selected %s key instead of the mock platform", async provider => {
  const binding = { source: "user", provider, credentialId: "selected" } as const;
  const view = await setup({ capability: { ...mock, byokProviders: [provider] }, handle: call => {
    if (call.path === credentialsPath) return Response.json({ credentials: [
      { id: binding.credentialId, provider, status: "active", label: "Project" },
    ] });
    if (call.method === "POST") return Response.json({ batch: batchOf("running", [page(0), page(1)], {
      providerMode: "real", imageBilling: binding, idempotencyKey: String(call.body?.idempotencyKey),
    }) });
  } });
  await click("Tạo 2 ảnh");
  const sheet = within(screen.getByRole("dialog"));
  expect(sheet.getByText(/ảnh là ảnh mẫu/)).toBeTruthy();
  fireEvent.change(sheet.getByRole("combobox", { name: "Nguồn phí" }), { target: { value: provider } });
  expect(sheet.getByText(/Nhà cung cấp thật: mỗi ảnh có thể phát sinh phí/)).toBeTruthy();
  expect(sheet.getByRole("button", { name: "Tạo 2 ảnh" })).toHaveProperty("disabled", true);
  fireEvent.change(sheet.getByRole("combobox", { name: "Khóa cá nhân" }), { target: { value: binding.credentialId } });
  await click("Tạo 2 ảnh", sheet);
  expect(view.posts().map(call => call.body?.imageBilling)).toEqual([binding]);
  expect(screen.queryByRole("dialog")).toBeNull();
});
