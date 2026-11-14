import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { createHash } from "node:crypto";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { PlanningWorkspace } from "./PlanningWorkspace";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const userId = "99999999-9999-4999-8999-999999999999";
const planning = `/api/v1/projects/${projectId}/artifacts/${artifactId}/planning`;
const createdAt = "2026-11-14T00:00:00Z";
const jobId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const backupKey = `infocraft:analysis:${userId}:${projectId}:${artifactId}`;

const articleText = "Ngày 15/01/2025, phường ghi nhận 120 hộ tham gia phân loại rác tại nguồn. Khối lượng đạt 12.400 kg.";

type SourceRow = {
  id: string; projectId: string; artifactId: string; createdAt: string;
  kind: string; title: string; text: string; contentHash: string;
  parentSourceId: string | null;
  provenance: {
    submittedUrl: string; finalUrl: string; fetchedAt: string;
    extractorVersion: string; extractedContentHash: string;
    editedByUser: boolean; titleTruncated: boolean;
  } | null;
};
type Call = { method: string; path: string; body: Record<string, unknown> | undefined };
type ServerState = {
  version: number;
  sourceId: string | null;
  briefId: string | null;
  sources: Map<string, SourceRow>;
  calls: Call[];
  job: Record<string, unknown> | null;
  jobStatuses: string[];
  jobError: { code: string; retryable: boolean } | null;
  onEnqueue?: (body: Record<string, unknown>) => Response | Promise<Response> | undefined;
};

function sha256(text: string) {
  return createHash("sha256").update(text, "utf8").digest("hex");
}

function importedSource(state: ServerState, text = articleText, title = "Chương trình thu gom"): SourceRow {
  const row: SourceRow = {
    id: crypto.randomUUID(), projectId, artifactId, createdAt, kind: "url",
    title, text, contentHash: sha256(text), parentSourceId: null,
    provenance: {
      submittedUrl: "https://example.test/article?q=1", finalUrl: "https://example.test/article",
      fetchedAt: createdAt, extractorVersion: "s4-url-v1",
      extractedContentHash: sha256(text), editedByUser: false, titleTruncated: false,
    },
  };
  state.sources.set(row.id, row);
  return row;
}

function workspace(state: ServerState) {
  return {
    projectId, artifactId, version: state.version, sourceId: state.sourceId, briefId: state.briefId,
    analysisId: null, directionSetId: null, directionId: null, outlineId: null, approvedOutlineId: null, updatedAt: null,
  };
}

function server(initial: Partial<ServerState> = {}) {
  const state: ServerState = {
    version: 0, sourceId: null, briefId: null, sources: new Map(), calls: [],
    job: null, jobStatuses: [], jobError: null, ...initial,
  };
  const problem = (status: number, code: string) =>
    Response.json({ error: { code, message: code, retryable: false } }, { status });
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, options?: RequestInit) => {
    const path = String(input).replace(/^https?:\/\/[^/]+/, "");
    const method = (options?.method ?? "GET").toUpperCase();
    const body = typeof options?.body === "string" ? JSON.parse(options.body) as Record<string, unknown> : undefined;
    state.calls.push({ method, path, body });
    if (path === "/api/v1/auth/me") {
      return Response.json({ user: { id: userId, displayName: "Alex", email: "alex@example.com" } });
    }
    if (path === `${planning}/workspace`) {
      if (method === "GET") {
        return Response.json({ workspace: workspace(state), articlePlanning: { enabled: true, schemaVersion: 1 } });
      }
      if (body!.baseWorkspaceVersion !== state.version) return problem(409, "workspace_conflict");
      if (typeof body!.sourceId === "string" && !state.sources.has(body!.sourceId)) return problem(422, "invalid_references");
      state.version += 1;
      state.sourceId = body!.sourceId as string | null;
      state.briefId = body!.briefId as string | null;
      return Response.json({ workspace: workspace(state) });
    }
    if (path === `${planning}/url-import-jobs` && method === "POST") {
      const custom = state.onEnqueue?.(body!);
      if (custom) return custom;
      state.job = {
        id: jobId, projectId, artifactId, kind: "url_import", status: "queued",
        idempotencyKey: body!.idempotencyKey, baseWorkspaceVersion: body!.baseWorkspaceVersion,
        submittedUrl: body!.url, inputRefs: { sourceId: "", briefId: "" },
        result: null, error: null, providerMode: "none", createdAt, updatedAt: createdAt,
      };
      return Response.json({ job: state.job }, { status: 202 });
    }
    if (path.startsWith(`${planning}/jobs`) && method === "GET") {
      if (!state.job) return Response.json({ items: [] });
      const keyFilter = new URL(`http://x${path}`).searchParams.get("idempotencyKey");
      if (keyFilter && state.job.idempotencyKey !== keyFilter) return Response.json({ items: [] });
      const status = state.jobStatuses.length > 0 ? state.jobStatuses.shift()! : String(state.job.status);
      state.job = { ...state.job, status };
      if (status === "failed") state.job = { ...state.job, error: state.jobError ?? { code: "url_blocked", retryable: false } };
      if (status === "succeeded" && !state.job.result) {
        const created = importedSource(state);
        state.job = { ...state.job, result: { resourceType: "source", id: created.id } };
      }
      if (path.includes("/jobs/")) return Response.json({ job: state.job });
      return Response.json({ items: [state.job] });
    }
    const sourceMatch = path.match(new RegExp(`^${planning}/sources/([^/]+)$`));
    if (sourceMatch && method === "GET") {
      const found = state.sources.get(sourceMatch[1]);
      return found ? Response.json({ source: found }) : problem(404, "not_found");
    }
    if (path === `${planning}/sources` && method === "POST") {
      const parent = body!.parentSourceId ? state.sources.get(String(body!.parentSourceId)) : null;
      const row: SourceRow = {
        id: crypto.randomUUID(), projectId, artifactId, createdAt, kind: parent?.kind ?? "text",
        title: String(body!.title ?? ""), text: String(body!.text ?? ""),
        contentHash: sha256(String(body!.text ?? "")), parentSourceId: (body!.parentSourceId as string) ?? null,
        provenance: parent ? { ...parent.provenance!, editedByUser: true } : null,
      };
      state.sources.set(row.id, row);
      return Response.json({ source: row }, { status: 201 });
    }
    return problem(404, "not_found");
  });
  return state;
}

async function renderWorkspace() {
  const onNavigationStateChange = vi.fn();
  await act(async () => {
    render(<PlanningWorkspace projectId={projectId} artifactId={artifactId} onNavigationStateChange={onNavigationStateChange} />);
  });
  return { onNavigationStateChange };
}

const flush = async (ms = 0) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const click = async (name: string | RegExp) => {
  fireEvent.click(screen.getByRole("button", { name }));
  await flush();
};
const callsOf = (state: ServerState, method: string, suffix: string) =>
  state.calls.filter(call => call.method === method && call.path.includes(suffix));
const urlInput = () => screen.getByLabelText("Địa chỉ bài viết (http/https)") as HTMLInputElement;
const typeUrl = (value: string) => fireEvent.change(urlInput(), { target: { value } });
const fetchButton = () => screen.getByRole("button", { name: "Lấy nội dung" }) as HTMLButtonElement;
const tick = 1600; // one poll interval (1500ms) plus margin

beforeEach(() => { vi.useFakeTimers(); sessionStorage.clear(); localStorage.clear(); });
afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); });

async function openUrlTab() {
  fireEvent.click(screen.getByRole("tab", { name: "Nhập từ URL" }));
  await flush();
}

it("S4-01b-T01: fetch, preview, confirm — nothing binds before the user confirms", async () => {
  const state = server();
  await renderWorkspace();
  await openUrlTab();
  typeUrl("https://example.test/article?q=1");
  expect(fetchButton().disabled).toBe(false);
  await click("Lấy nội dung");
  const enqueues = callsOf(state, "POST", "/url-import-jobs");
  expect(enqueues).toHaveLength(1);
  expect(enqueues[0].body).toMatchObject({ url: "https://example.test/article?q=1", baseWorkspaceVersion: 0 });
  expect(String(enqueues[0].body!.idempotencyKey)).toMatch(/^[0-9a-f-]{36}$/);
  expect(screen.getByText("Đang chờ đến lượt lấy nội dung…")).toBeTruthy();
  // Nothing is bound or analysed while the job runs.
  expect(callsOf(state, "PUT", "/workspace")).toHaveLength(0);
  state.jobStatuses.push("running", "succeeded");
  await flush(tick);
  expect(screen.getByText("Đang lấy nội dung từ trang web…")).toBeTruthy();
  await flush(tick);
  const preview = screen.getByLabelText("Nội dung trang") as HTMLTextAreaElement;
  expect(preview.value).toBe(articleText);
  expect(screen.getByText("Chưa gắn vào bản làm việc")).toBeTruthy();
  expect(callsOf(state, "PUT", "/workspace")).toHaveLength(0);
  expect(callsOf(state, "POST", "/analysis-jobs")).toHaveLength(0);
  await click("Dùng nội dung này");
  const binds = callsOf(state, "PUT", "/workspace");
  expect(binds).toHaveLength(1);
  expect(binds[0].body).toMatchObject({ baseWorkspaceVersion: 0, analysisId: null });
  expect(state.sourceId).toBe(binds[0].body!.sourceId);
  expect(state.version).toBe(1);
  expect(screen.getByText("Đã gắn vào bản làm việc")).toBeTruthy();
  // Unedited confirm binds the fetched snapshot directly: no child source.
  expect(callsOf(state, "POST", "/sources")).toHaveLength(0);
  expect(callsOf(state, "POST", "/analysis-jobs")).toHaveLength(0);
  // Reload shows the bound source in the text tab.
  cleanup();
  await renderWorkspace();
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe(articleText);
  expect(screen.getByText("Đã lưu")).toBeTruthy();
});

it("S4-01b-T02: editing the preview creates a child source with the parent lineage", async () => {
  const state = server();
  await renderWorkspace();
  await openUrlTab();
  typeUrl("https://example.test/article?q=1");
  await click("Lấy nội dung");
  state.jobStatuses.push("succeeded");
  await flush(tick);
  const edited = articleText + " Câu người dùng bổ sung.";
  fireEvent.change(screen.getByLabelText("Nội dung trang"), { target: { value: edited } });
  await click("Dùng nội dung này");
  const creates = callsOf(state, "POST", "/sources");
  expect(creates).toHaveLength(1);
  const originalId = (state.job!.result as { id: string }).id;
  expect(creates[0].body).toMatchObject({ text: edited, parentSourceId: originalId });
  const binds = callsOf(state, "PUT", "/workspace");
  expect(binds).toHaveLength(1);
  expect(binds[0].body!.sourceId).toBe(state.sourceId);
  const child = state.sources.get(state.sourceId!)!;
  expect(child.id).not.toBe(originalId);
  expect(child.parentSourceId).toBe(originalId);
  expect(child.provenance!.editedByUser).toBe(true);
  // The original snapshot keeps its hash.
  const original = state.sources.get(originalId)!;
  expect(original.contentHash).toBe(sha256(articleText));
  expect(original.provenance!.editedByUser).toBe(false);
});

it("S4-01b-T08: switching methods keeps both drafts; paste guidance appears on failure", async () => {
  const state = server();
  await renderWorkspace();
  // Text draft first.
  fireEvent.change(screen.getByLabelText("Nội dung bài viết"), { target: { value: "Bản nháp dán của tôi." } });
  await openUrlTab();
  typeUrl("https://example.test/article");
  await click("Lấy nội dung");
  // Fetching must not touch the paste draft.
  fireEvent.click(screen.getByRole("tab", { name: "Dán văn bản" }));
  await flush();
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("Bản nháp dán của tôi.");
  fireEvent.click(screen.getByRole("tab", { name: "Nhập từ URL" }));
  await flush();
  expect(urlInput().value).toBe("https://example.test/article");
  state.jobStatuses.push("failed");
  state.jobError = { code: "url_blocked", retryable: false };
  await flush(tick);
  const alert = screen.getByRole("alert");
  expect(alert.textContent).toContain("Địa chỉ không trỏ tới trang công khai");
  expect(alert.textContent).toContain("chuyển sang dán văn bản");
  await click("Chuyển sang dán văn bản");
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("Bản nháp dán của tôi.");
});

it("S4-01b-T12: double click makes one job; timeout retry reuses the key; a terminal failure starts a new one", async () => {
  const state = server();
  await renderWorkspace();
  await openUrlTab();
  typeUrl("https://example.test/article");
  // Double click: the mutate guard serializes the two clicks into one POST.
  fireEvent.click(fetchButton());
  fireEvent.click(fetchButton());
  await flush();
  expect(callsOf(state, "POST", "/url-import-jobs")).toHaveLength(1);
  const firstKey = String(callsOf(state, "POST", "/url-import-jobs")[0].body!.idempotencyKey);

  // Stop waiting only stops the browser polling; the job stays queued.
  await click("Dừng chờ");
  const jobReads = () => state.calls.filter(call => call.method === "GET" && call.path.includes("/jobs/")).length;
  await flush(tick * 3);
  expect(jobReads()).toBe(0);
  await click("Kiểm tra trạng thái");
  await flush(tick);
  expect(jobReads()).toBeGreaterThanOrEqual(1);

  // Terminal failure → retry uses a NEW key.
  state.jobStatuses.push("failed");
  state.jobError = { code: "upstream_timeout", retryable: true };
  await flush(tick);
  expect(screen.getByRole("alert").textContent).toContain("Trang không phản hồi kịp thời");
  await click("Thử lấy lại");
  await click("Lấy nội dung");
  const enqueues = callsOf(state, "POST", "/url-import-jobs");
  expect(enqueues).toHaveLength(2);
  expect(enqueues[1].body!.idempotencyKey).not.toBe(firstKey);
});

it("S4-01b-T12: an enqueue whose response is lost retries with the SAME key", async () => {
  const state = server();
  let failures = 1;
  state.onEnqueue = () => {
    if (failures-- > 0) return Promise.reject(new TypeError("network"));
    return undefined;
  };
  await renderWorkspace();
  await openUrlTab();
  typeUrl("https://example.test/article");
  await click("Lấy nội dung");
  expect(screen.getByRole("alert").textContent).toBeTruthy();
  expect(callsOf(state, "POST", "/url-import-jobs")).toHaveLength(1);
  // The attempt survived the network error; the next click replays it.
  state.onEnqueue = undefined;
  await click("Lấy nội dung");
  const enqueues = callsOf(state, "POST", "/url-import-jobs");
  expect(enqueues).toHaveLength(2);
  expect(enqueues[1].body!.idempotencyKey).toBe(enqueues[0].body!.idempotencyKey);
  expect(callsOf(state, "PUT", "/workspace")).toHaveLength(0);
});

it("S4-01b: a saved attempt is recovered on reload with GET only", async () => {
  const state = server();
  const key = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1";
  const attempt = { url: "https://example.test/article", idempotencyKey: key, baseWorkspaceVersion: 0, createdAt: Date.now() };
  sessionStorage.setItem(backupKey, JSON.stringify({ urlDraft: "https://example.test/article", urlAttempt: attempt }));
  // The job already exists under that key and its response was lost.
  state.job = {
    id: jobId, projectId, artifactId, kind: "url_import", status: "succeeded",
    idempotencyKey: key, baseWorkspaceVersion: 0, submittedUrl: "https://example.test/article",
    inputRefs: { sourceId: "", briefId: "" }, result: null, error: null, providerMode: "none",
    createdAt, updatedAt: createdAt,
  };
  state.jobStatuses.push("succeeded");
  await renderWorkspace();
  await openUrlTab();
  expect(urlInput().value).toBe("https://example.test/article");
  // Recovery resumes with GET jobs — never re-creates the job.
  expect(callsOf(state, "POST", "/url-import-jobs")).toHaveLength(0);
  const jobGets = state.calls.filter(call => call.method === "GET" && call.path.includes("/jobs"));
  expect(jobGets.length).toBeGreaterThan(0);
  expect(jobGets[0].path).toContain(`idempotencyKey=${key}`);
  expect((screen.getByLabelText("Nội dung trang") as HTMLTextAreaElement).value).toBe(articleText);
  expect(screen.getByText("Chưa gắn vào bản làm việc")).toBeTruthy();
  expect(callsOf(state, "POST", "/url-import-jobs")).toHaveLength(0);
});
