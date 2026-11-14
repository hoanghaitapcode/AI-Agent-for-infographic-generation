import { act, cleanup, fireEvent, screen, within } from "@testing-library/react";
import { createHash } from "node:crypto";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { PlanningWorkspace } from "./PlanningWorkspace";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const userId = "99999999-9999-4999-8999-999999999999";
const otherUserId = "88888888-8888-4888-8888-888888888888";
const planning = `/api/v1/projects/${projectId}/artifacts/${artifactId}/planning`;
const createdAt = "2026-11-14T00:00:00Z";
const backupKey = `infocraft:analysis:${userId}:${projectId}:${artifactId}`;

type SourceRow = {
  id: string; projectId: string; artifactId: string; createdAt: string;
  kind: string; title: string; text: string; contentHash: string;
  parentSourceId: string | null; provenance: Record<string, unknown> | null;
};
type Call = { method: string; path: string; body: Record<string, unknown> | undefined };
type ServerState = {
  version: number;
  sourceId: string | null;
  briefId: string | null;
  sources: Map<string, SourceRow>;
  briefs: Map<string, Record<string, unknown>>;
  calls: Call[];
  authUser: { id: string; displayName: string; email: string };
  onPostSource?: (body: Record<string, unknown>) => Response | Promise<Response> | undefined;
  onPutWorkspace?: (body: Record<string, unknown>) => Response | Promise<Response> | undefined;
};

function sha256(text: string) {
  return createHash("sha256").update(text, "utf8").digest("hex");
}

function workspace(state: ServerState) {
  return {
    projectId, artifactId, version: state.version, sourceId: state.sourceId, briefId: state.briefId,
    analysisId: null, directionSetId: null, directionId: null, outlineId: null, approvedOutlineId: null, updatedAt: null,
  };
}

function row(state: ServerState, text: string, title = ""): SourceRow {
  const source: SourceRow = {
    id: crypto.randomUUID(), projectId, artifactId, createdAt, kind: "text",
    title, text, contentHash: sha256(text), parentSourceId: null, provenance: null,
  };
  state.sources.set(source.id, source);
  return source;
}

function server(initial: Partial<ServerState> = {}) {
  const state: ServerState = {
    version: 0, sourceId: null, briefId: null, sources: new Map(), briefs: new Map(), calls: [],
    authUser: { id: userId, displayName: "Alex", email: "alex@example.com" },
    ...initial,
  };
  const problem = (status: number, code: string) =>
    Response.json({ error: { code, message: code, retryable: false } }, { status });
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = String(input).replace(/^https?:\/\/[^/]+/, "");
    const method = (init?.method ?? "GET").toUpperCase();
    const body = typeof init?.body === "string" ? JSON.parse(init.body) as Record<string, unknown> : undefined;
    state.calls.push({ method, path, body });
    if (path === "/api/v1/auth/me") return Response.json({ user: state.authUser });
    if (path === `${planning}/workspace`) {
      if (method === "GET") {
        return Response.json({ workspace: workspace(state), articlePlanning: { enabled: true, schemaVersion: 1 } });
      }
      const custom = state.onPutWorkspace?.(body!);
      if (custom) return custom;
      if (body!.baseWorkspaceVersion !== state.version) return problem(409, "workspace_conflict");
      if (typeof body!.sourceId === "string" && !state.sources.has(body!.sourceId)) return problem(422, "invalid_references");
      if (typeof body!.briefId === "string" && !state.briefs.has(body!.briefId)) return problem(422, "invalid_references");
      state.version += 1;
      state.sourceId = body!.sourceId as string | null;
      state.briefId = body!.briefId as string | null;
      return Response.json({ workspace: workspace(state) });
    }
    const sourceMatch = path.match(new RegExp(`^${planning}/sources/([^/]+)$`));
    if (sourceMatch && method === "GET") {
      const found = state.sources.get(sourceMatch[1]);
      return found ? Response.json({ source: found }) : problem(404, "not_found");
    }
    if (path === `${planning}/sources` && method === "POST") {
      const custom = state.onPostSource?.(body!);
      if (custom) return custom;
      const created = row(state, String(body!.text ?? ""), String(body!.title ?? ""));
      return Response.json({ source: created }, { status: 201 });
    }
    const briefMatch = path.match(new RegExp(`^${planning}/briefs/([^/]+)$`));
    if (briefMatch && method === "GET") {
      const found = state.briefs.get(briefMatch[1]);
      return found ? Response.json({ brief: found }) : problem(404, "not_found");
    }
    return problem(404, "not_found");
  });
  return state;
}

function seedBrief(state: ServerState) {
  const brief = {
    id: crypto.randomUUID(), projectId, artifactId, createdAt, goal: "summarize",
    audience: "Người đọc phổ thông", detail: "standard", contentLanguage: "vi",
    desiredPageCount: "auto", mustKeepNotes: [],
  };
  state.briefs.set(brief.id, brief);
  state.briefId = brief.id;
  return brief;
}

async function renderWorkspace() {
  const onNavigationStateChange = vi.fn();
  await act(async () => {
    render(<PlanningWorkspace projectId={projectId} artifactId={artifactId} onNavigationStateChange={onNavigationStateChange} />);
  });
  return { onNavigationStateChange };
}

const flush = async (ms = 0) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
// The save chain spans several fetch/parse awaits whose settle point varies with
// runtime scheduling; retry assertions across real act boundaries instead of
// racing a single flush (S4-01a-T06/AC03 flaked on loaded CI runners).
const settled = async (assertion: () => void, attempts = 25) => {
  for (let attempt = 0; ; attempt++) {
    try { assertion(); return; } catch (error) {
      if (attempt >= attempts) throw error;
      await flush();
    }
  }
};
const click = async (name: string | RegExp) => {
  fireEvent.click(screen.getByRole("button", { name }));
  await flush();
};
const type = (value: string) => {
  fireEvent.change(screen.getByLabelText("Nội dung bài viết"), { target: { value } });
};
const saveButton = () => screen.getByRole("button", { name: "Dùng nội dung này" }) as HTMLButtonElement;
const callsOf = (state: ServerState, method: string, suffix: string) =>
  state.calls.filter(call => call.method === method && call.path.endsWith(suffix));

beforeEach(() => { vi.useFakeTimers(); sessionStorage.clear(); localStorage.clear(); });
afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); });

it("S4-01a-T01: an accented article is saved verbatim and shows Đã lưu only after the bind", async () => {
  const state = server();
  let releaseBind: (() => void) | undefined;
  state.onPutWorkspace = body => new Promise<Response>(resolve => {
    releaseBind = () => {
      state.version += 1;
      state.sourceId = body.sourceId as string;
      resolve(Response.json({ workspace: workspace(state) }));
    };
  });
  const article = "Tái chế đúng cách: 120 hộ tham gia năm 2025.";
  await renderWorkspace();
  // Nothing is written before the explicit save (no autosave).
  expect(callsOf(state, "POST", "/sources")).toHaveLength(0);
  expect(callsOf(state, "PUT", "/workspace")).toHaveLength(0);
  type(article);
  expect(screen.getByText("44 / 50.000 ký tự Unicode")).toBeTruthy();
  expect(screen.getByText("Chưa lưu")).toBeTruthy();
  await click("Dùng nội dung này");
  // The bind is pending: saving is announced, "Đã lưu" is not.
  expect(screen.getByText("Đang lưu…")).toBeTruthy();
  expect(screen.queryByText("Đã lưu")).toBeNull();
  const posts = callsOf(state, "POST", "/sources");
  expect(posts).toHaveLength(1);
  expect(posts[0].body).toMatchObject({ title: "", text: article, parentSourceId: null });
  expect(String(posts[0].body!.idempotencyKey)).toMatch(/^[0-9a-f-]{36}$/);
  await act(async () => { releaseBind!(); });
  await settled(() => expect(screen.getByText("Đã lưu")).toBeTruthy());
  expect(state.version).toBe(1);
  expect(state.sourceId).toBeTruthy();
  expect(state.sources.has(state.sourceId!)).toBe(true);
  const binds = callsOf(state, "PUT", "/workspace");
  expect(binds).toHaveLength(1);
  expect(binds[0].body).toMatchObject({ baseWorkspaceVersion: 0, sourceId: state.sourceId, briefId: null, analysisId: null });
  // Reload: the same text comes back from the server.
  cleanup();
  await renderWorkspace();
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe(article);
  expect(screen.getByText("Đã lưu")).toBeTruthy();
});

it("S4-01a-T02: whitespace-only input shows a field error and never POSTs", async () => {
  const state = server();
  await renderWorkspace();
  type("   \n\t ");
  expect(screen.getByRole("alert").textContent).toContain("Nội dung bài viết không được để trống.");
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).getAttribute("aria-invalid")).toBe("true");
  expect(saveButton().disabled).toBe(true);
  await flush(10_000);
  expect(callsOf(state, "POST", "/sources")).toHaveLength(0);
  // Direct submit attempts are blocked as well.
  fireEvent.submit(saveButton().closest("form")!);
  await flush();
  expect(callsOf(state, "POST", "/sources")).toHaveLength(0);
});

it("S4-01a-T03/T04: the counter counts code points and an over-limit article is rejected locally", async () => {
  const state = server();
  await renderWorkspace();
  type("😀 e\u0301\r\n");
  // The textarea API value normalizes CRLF to LF (as browsers do), so this is
  // five code points: 😀, space, e, combining acute, LF. Raw CRLF bytes are
  // covered by the backend contract test.
  expect(screen.getByText("5 / 50.000 ký tự Unicode")).toBeTruthy();
  type("a".repeat(50_001));
  expect(screen.getByRole("alert").textContent).toContain("vượt quá 50.000 ký tự Unicode");
  expect(saveButton().disabled).toBe(true);
  await flush(10_000);
  expect(callsOf(state, "POST", "/sources")).toHaveLength(0);
});

it("S4-01a-T05: a lost response retries with the same payload and idempotency key", async () => {
  const state = server();
  let postFailures = 1;
  state.onPostSource = body => {
    if (postFailures-- > 0) return Promise.reject(new TypeError("network"));
    const created = row(state, String(body.text), String(body.title));
    return Response.json({ source: created }, { status: 201 });
  };
  await renderWorkspace();
  type("Bài viết thử lại.");
  await click("Dùng nội dung này");
  await settled(() => expect(screen.getByRole("alert").textContent).toContain("Chưa xác nhận được kết quả"));
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("Bài viết thử lại.");
  expect(callsOf(state, "POST", "/sources")).toHaveLength(1);
  await click("Thử lưu lại");
  await settled(() => {
    expect(callsOf(state, "PUT", "/workspace")).toHaveLength(1);
    expect(screen.getByText("Đã lưu")).toBeTruthy();
  });
  const posts = callsOf(state, "POST", "/sources");
  expect(posts).toHaveLength(2);
  expect(posts[1].body).toEqual(posts[0].body);

  // A bind that fails after the commit is retried without another POST.
  cleanup();
  const second = server({ version: 1 });
  let bindFailures = 1;
  second.onPutWorkspace = body => {
    if (bindFailures-- > 0) return Promise.reject(new TypeError("network"));
    second.version += 1;
    second.sourceId = body.sourceId as string;
    return Response.json({ workspace: workspace(second) });
  };
  await renderWorkspace();
  type("Bài đã tạo snapshot.");
  await click("Dùng nội dung này");
  expect(callsOf(second, "POST", "/sources")).toHaveLength(1);
  await settled(() => expect(screen.getByRole("alert").textContent).toContain("Chưa xác nhận được kết quả"));
  await click("Thử lưu lại");
  await settled(() => expect(screen.getByText("Đã lưu")).toBeTruthy());
  expect(callsOf(second, "POST", "/sources")).toHaveLength(1);
  const binds = callsOf(second, "PUT", "/workspace");
  expect(binds).toHaveLength(2);
  expect(binds[1].body!.idempotencyKey).toBe(binds[0].body!.idempotencyKey);
});

it("S4-01a-T06: a 409 keeps the local text and offers the local version after showing the server state", async () => {
  // Tab B already bound its own source; the workspace moved past our base.
  const state = server();
  const tabB = row(state, "Nguồn của tab B.", "Bài của B");
  state.version = 1;
  state.sourceId = tabB.id;
  let conflicted = false;
  state.onPutWorkspace = body => {
    if (!conflicted) {
      conflicted = true;
      state.version = 2;
      return Response.json({ error: { code: "workspace_conflict", message: "conflict", retryable: false } }, { status: 409 });
    }
    state.version += 1;
    state.sourceId = body.sourceId as string;
    return Response.json({ workspace: workspace(state) });
  };
  await renderWorkspace();
  type("Bản của tôi.");
  await click("Dùng nội dung này");
  await settled(() => {
    expect(screen.getByRole("alert").textContent).toContain("Bản làm việc đã thay đổi");
    expect(screen.getByText(/Máy chủ đang ở phiên bản 2, bài viết nguồn hiện là “Bài của B”/)).toBeTruthy();
  });
  // The local text is kept, the server is not overwritten.
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("Bản của tôi.");
  expect(state.version).toBe(2);
  expect(state.sourceId).toBe(tabB.id);
  const mySource = [...state.sources.values()].find(source => source.text === "Bản của tôi.")!;
  expect(mySource).toBeTruthy();
  // Tab B's snapshot is still readable (never overwritten).
  const readB = await fetch(`${planning}/sources/${tabB.id}`);
  expect(readB.status).toBe(200);
  await click("Dùng bản của tôi");
  await settled(() => {
    expect(screen.getByText("Đã lưu")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });
  const binds = callsOf(state, "PUT", "/workspace");
  expect(binds).toHaveLength(2);
  expect(binds[1].body).toMatchObject({ baseWorkspaceVersion: 2, sourceId: mySource.id });
  expect(binds[1].body!.idempotencyKey).toBe(binds[0].body!.idempotencyKey);
  expect(state.sourceId).toBe(mySource.id);
  expect(state.version).toBe(3);
});

it("S4-01a-T07: a 401 keeps the draft without auto-retry, and drafts stay with their user", async () => {
  const state = server();
  state.onPostSource = () => Response.json({ error: { code: "unauthenticated", message: "401", retryable: false } }, { status: 401 });
  await renderWorkspace();
  type("Bản nháp của A.");
  await click("Dùng nội dung này");
  await settled(() => expect(screen.getByRole("alert").textContent).toContain("Phiên đăng nhập đã hết hạn"));
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("Bản nháp của A.");
  await flush(10_000);
  expect(callsOf(state, "POST", "/sources")).toHaveLength(1);

  // Another account's stored draft is never restored into this session.
  sessionStorage.clear();
  sessionStorage.setItem(`infocraft:analysis:${otherUserId}:${projectId}:${artifactId}`,
    JSON.stringify({ drafts: { source: { title: "", text: "Bản nháp của B." } } }));
  cleanup();
  await renderWorkspace();
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("");

  // The same user's draft is restored as a choice, not applied silently over the server.
  const withServer = server();
  const stored = row(withServer, "Bản trên máy chủ.", "Đã lưu");
  withServer.version = 1;
  withServer.sourceId = stored.id;
  sessionStorage.setItem(backupKey, JSON.stringify({ drafts: { source: { title: "", text: "Bản nháp của A." } } }));
  cleanup();
  await renderWorkspace();
  expect(screen.getByText("Trình duyệt này có bản nháp chưa lưu của bài viết nguồn.")).toBeTruthy();
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("Bản nháp của A.");
  expect(callsOf(withServer, "POST", "/sources")).toHaveLength(0);
  expect(callsOf(withServer, "PUT", "/workspace")).toHaveLength(0);
  await click("Dùng bản đã lưu");
  expect((screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement).value).toBe("Bản trên máy chủ.");
  expect(screen.queryByText("Trình duyệt này có bản nháp chưa lưu của bài viết nguồn.")).toBeNull();
  expect(callsOf(withServer, "PUT", "/workspace")).toHaveLength(0);
});

it("S4-01a-T08: a source containing HTML/script is rendered as plain text and never executed", async () => {
  const state = server();
  const payload = "<script>window.__pwned = 1;</script> Bài viết";
  await renderWorkspace();
  type(payload);
  await click("Dùng nội dung này");
  await settled(() => expect(screen.getByText("Đã lưu")).toBeTruthy());
  const stored = [...state.sources.values()].at(-1)!;
  expect(stored.text).toBe(payload);
  expect(stored.contentHash).toBe(sha256(payload));
  cleanup();
  await renderWorkspace();
  const textarea = screen.getByLabelText("Nội dung bài viết") as HTMLTextAreaElement;
  expect(textarea.value).toBe(payload);
  expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined();
  expect(document.querySelectorAll("script").length).toBe(0);
});

it("S4-01a-AC03: saving a source announces that the analysis must run again", async () => {
  const state = server();
  seedBrief(state);
  await renderWorkspace();
  // Without a source the notice is not shown yet.
  expect(screen.queryByText("Bài viết đã gắn vào bản làm việc. Hãy chạy phân tích để có kết quả mới.")).toBeNull();
  type("Bài viết mới.");
  await click("Dùng nội dung này");
  const sourcePanel = screen.getByRole("tabpanel", { name: "Dán văn bản" });
  await settled(() => {
    expect(within(sourcePanel).getByText("Đã lưu")).toBeTruthy();
    expect(screen.getByText("Bài viết đã gắn vào bản làm việc. Hãy chạy phân tích để có kết quả mới.")).toBeTruthy();
  });
  expect(state.briefId).toBeTruthy();
  expect(state.version).toBe(1);
});
