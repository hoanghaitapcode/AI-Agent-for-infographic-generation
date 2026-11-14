import { act, cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { PlanningWorkspace } from "./PlanningWorkspace";

const projectId = "11111111-1111-4111-8111-111111111111";
const artifactId = "22222222-2222-4222-8222-222222222222";
const userId = "99999999-9999-4999-8999-999999999999";
const planning = `/api/v1/projects/${projectId}/artifacts/${artifactId}/planning`;
const createdAt = "2026-11-14T00:00:00Z";

type Call = { method: string; path: string };
type ServerState = { version: number; sourceId: string | null; calls: Call[] };

function server(initial: Partial<ServerState> = {}) {
  const state: ServerState = { version: 0, sourceId: null, calls: [], ...initial };
  const source = state.sourceId ? {
    id: state.sourceId, projectId, artifactId, createdAt, kind: "text",
    title: "Đã lưu", text: "Bài viết đã lưu trên máy chủ.",
    contentHash: "0".repeat(64), parentSourceId: null, provenance: null,
  } : null;
  vi.stubGlobal("fetch", async (input: RequestInfo | URL, init?: RequestInit) => {
    const path = String(input).replace(/^https?:\/\/[^/]+/, "");
    const method = (init?.method ?? "GET").toUpperCase();
    state.calls.push({ method, path });
    if (path === "/api/v1/auth/me") {
      return Response.json({ user: { id: userId, displayName: "Alex", email: "alex@example.com" } });
    }
    if (path === `${planning}/workspace`) {
      return Response.json({
        workspace: {
          projectId, artifactId, version: state.version, sourceId: state.sourceId,
          briefId: null, analysisId: null, directionSetId: null, directionId: null,
          outlineId: null, approvedOutlineId: null, updatedAt: null,
        },
        // The capability is disabled server-side: this is the state under test.
        articlePlanning: { enabled: false, schemaVersion: 1 },
      });
    }
    const sourceMatch = path.match(new RegExp(`^${planning}/sources/([^/]+)$`));
    if (sourceMatch && method === "GET") {
      return source ? Response.json({ source })
        : Response.json({ error: { code: "not_found", message: "not_found", retryable: false } }, { status: 404 });
    }
    if (path.startsWith(`${planning}/jobs`)) return Response.json({ items: [] });
    return Response.json({ error: { code: "not_found", message: "not_found", retryable: false } }, { status: 404 });
  });
  return state;
}

async function renderWorkspace() {
  await act(async () => {
    render(<PlanningWorkspace projectId={projectId} artifactId={artifactId} onNavigationStateChange={vi.fn()} />);
  });
}

const flush = async (ms = 0) => { await act(async () => { await vi.advanceTimersByTimeAsync(ms); }); };
const callsOf = (state: ServerState, method: string, suffix: string) =>
  state.calls.filter(call => call.method === method && call.path.endsWith(suffix));

beforeEach(() => { vi.useFakeTimers(); sessionStorage.clear(); localStorage.clear(); });
afterEach(() => { cleanup(); vi.useRealTimers(); vi.unstubAllGlobals(); });

it("S4-01-connect-T01: the disabled notice explains how to enable planning", async () => {
  server();
  await renderWorkspace();
  await flush();
  expect(screen.getByText(/Tính năng lập kế hoạch bài viết đang tắt ở backend/)).toBeTruthy();
  const hint = screen.getByText(/ENABLE_ARTICLE_PLANNING=true/);
  expect(hint.textContent).toContain("khởi động lại API");
});

it("S4-01-connect-T02: save and fetch buttons are disabled and clicks never hit the network", async () => {
  const state = server({ version: 1, sourceId: "33333333-3333-4333-8333-333333333333" });
  await renderWorkspace();
  await flush();

  // The source form renders (saved data exists) but the save button is disabled.
  const save = screen.getByRole("button", { name: "Dùng nội dung này" }) as HTMLButtonElement;
  expect(save.disabled).toBe(true);
  fireEvent.click(save);
  fireEvent.submit(save.closest("form")!);
  await flush(10_000);
  expect(callsOf(state, "POST", "/sources")).toHaveLength(0);
  expect(callsOf(state, "PUT", "/workspace")).toHaveLength(0);

  // The URL import tab: "Lấy nội dung" is disabled and a click enqueues nothing.
  fireEvent.click(screen.getByRole("tab", { name: "Nhập từ URL" }));
  await flush();
  const fetchButton = screen.getByRole("button", { name: "Lấy nội dung" }) as HTMLButtonElement;
  expect(fetchButton.disabled).toBe(true);
  fireEvent.click(fetchButton);
  await flush(10_000);
  expect(callsOf(state, "POST", "/url-import-jobs")).toHaveLength(0);
});
