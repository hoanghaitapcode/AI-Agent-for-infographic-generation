import { describe, expect, it, vi } from "vitest";
import { TransportError, assertSameOriginBase, createTransport, createAuthenticatedFetch } from "./transport";
import { createFakeTransport } from "./fake-transport";
import { APIError, requestJson } from "./client";

type FetchMock = ReturnType<typeof vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>>;

function jsonResponse(body: unknown, init: ResponseInit = {}) {
  return new Response(JSON.stringify(body), {
    ...init,
    headers: { "Content-Type": "application/json", ...(init.headers as Record<string, string> | undefined) },
  });
}

function fetchMock(impl: (input: RequestInfo | URL, init?: RequestInit) => Promise<Response>): FetchMock {
  return vi.fn<(input: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(impl);
}

function initOf(mock: FetchMock, index: number): RequestInit {
  return mock.mock.calls[index]![1] ?? {};
}

describe("shared transport (R13-T01/T03/T04)", () => {
  it("uses same-origin credentials for every request", async () => {
    const impl = fetchMock(async () => jsonResponse({ ok: true }));
    const request = createTransport({ fetchImpl: impl });
    await request("/api/v1/projects", { method: "POST", body: { name: "a" } }, ({ body }) => body as object);
    expect(impl).toHaveBeenCalledOnce();
    expect(initOf(impl, 0)).toMatchObject({ credentials: "same-origin" });
    expect(String(impl.mock.calls[0]![0])).toBe("/api/v1/projects");
  });

  it("sets JSON Content-Type only for plain objects, not FormData", async () => {
    const impl = fetchMock(async () => jsonResponse({}));
    const request = createTransport({ fetchImpl: impl });
    await request("/a", { body: { x: 1 } }, ({ body }) => body as object);
    expect(new Headers(initOf(impl, 0).headers).get("Content-Type")).toBe("application/json");

    const form = new FormData();
    form.append("f", "1");
    impl.mockClear();
    await request("/a", { body: form }, ({ body }) => body as object);
    expect(new Headers(initOf(impl, 0).headers).has("Content-Type")).toBe(false);
  });

  it("keeps status and code on HTTP errors including malformed bodies", async () => {
    const impl = fetchMock(async () => jsonResponse(
      { error: { code: "revision_conflict", message: "draft stays", currentRevision: 7 } },
      { status: 409 },
    ));
    const request = createTransport({ fetchImpl: impl });
    await expect(request("/a", {}, ({ body }) => body)).rejects.toMatchObject({
      kind: "http", status: 409, code: "revision_conflict", currentRevision: 7, message: "draft stays",
    });

    impl.mockResolvedValueOnce(new Response("<html>Bad Gateway</html>", { status: 502, statusText: "Bad Gateway" }));
    await expect(request("/a", {}, ({ body }) => body)).rejects.toMatchObject({
      kind: "http", status: 502,
    });
    const failure = await request("/a", {}, ({ body }) => body).catch((error: unknown) => error);
    expect(failure).toBeInstanceOf(TransportError);
    expect((failure as Error).message).not.toContain("<html>");
  });

  it("classifies timeout vs cancelled vs network without retrying", async () => {
    let calls = 0;
    const impl = fetchMock(async (_url, init) => {
      calls += 1;
      return await new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")));
      });
    });
    const request = createTransport({ fetchImpl: impl });
    const caller = new AbortController();

    await expect(request("/a", { timeoutMs: 5, signal: caller.signal }, ({ body }) => body))
      .rejects.toMatchObject({ kind: "timeout" });
    expect(calls).toBe(1);

    caller.abort("scope_changed");
    await expect(request("/a", { signal: caller.signal }, ({ body }) => body))
      .rejects.toMatchObject({ kind: "cancelled" });

    const network = createTransport({
      fetchImpl: async () => { throw new TypeError("Failed to fetch"); },
    });
    await expect(network("/a", {}, ({ body }) => body)).rejects.toMatchObject({ kind: "network" });
  });

  it.each([
    { status: 200, source: "deadline", expected: { kind: "timeout" } },
    { status: 409, source: "caller", expected: { kind: "cancelled", code: "scope_changed" } },
    { status: 200, source: "caller deadline", expected: { kind: "timeout" } },
  ])("honors $source after HTTP $status headers while reading JSON", async ({ status, source, expected }) => {
    const caller = new AbortController();
    let expire!: () => void;
    let startBody!: () => void;
    const bodyStarted = new Promise<void>(resolve => { startBody = resolve; });
    const clearTimeout = vi.fn();
    const decode = vi.fn();
    const request = createTransport({
      clock: {
        now: Date.now,
        setTimeout: handler => { expire = handler; return 1; },
        clearTimeout,
      },
      fetchImpl: async (_url, init) => {
        const body = new ReadableStream({
          start(controller) {
            init?.signal?.addEventListener("abort", () => controller.error(init.signal?.reason), { once: true });
          },
        });
        const response = new Response(body, { status, headers: { "Content-Type": "application/json" } });
        const read = response.json.bind(response);
        vi.spyOn(response, "json").mockImplementation(() => { startBody(); return read(); });
        return response;
      },
    });
    const result = expect(request("/a", { timeoutMs: 100, signal: caller.signal }, decode)).rejects.toMatchObject(expected);
    await bodyStarted;
    expect(clearTimeout).not.toHaveBeenCalled();
    if (source === "deadline") expire();
    else caller.abort(source === "caller deadline" ? "timeout" : "scope_changed");
    await result;
    expect(clearTimeout).toHaveBeenCalledWith(1);
    expect(decode).not.toHaveBeenCalled();
  });

  it("authenticatedFetch applies same-origin and CSRF on mutations only", async () => {
    const impl = fetchMock(async () => jsonResponse({}));
    const client = createAuthenticatedFetch(impl, () => "csrf");
    await client("/api/v1/auth/me");
    expect(new Headers(initOf(impl, 0).headers).has("X-CSRF-Token")).toBe(false);
    await client("/api/v1/document", { method: "PUT" });
    expect(initOf(impl, 1)).toMatchObject({ credentials: "same-origin" });
    expect(new Headers(initOf(impl, 1).headers).get("X-CSRF-Token")).toBe("csrf");
  });

  it("rejects a nonempty NEXT_PUBLIC_API_URL with a migration message", () => {
    const previous = process.env.NEXT_PUBLIC_API_URL;
    process.env.NEXT_PUBLIC_API_URL = "https://legacy.example";
    try {
      expect(() => assertSameOriginBase()).toThrow(/NEXT_PUBLIC_API_URL|API_INTERNAL_URL/);
    } finally {
      if (previous === undefined) delete process.env.NEXT_PUBLIC_API_URL;
      else process.env.NEXT_PUBLIC_API_URL = previous;
    }
    process.env.NEXT_PUBLIC_API_URL = "";
    try {
      expect(() => assertSameOriginBase()).not.toThrow();
    } finally {
      if (previous === undefined) delete process.env.NEXT_PUBLIC_API_URL;
      else process.env.NEXT_PUBLIC_API_URL = previous;
    }
  });

  it("fake transport serves the same request surface as production", async () => {
    const fake = createFakeTransport(() => ({
      ok: false,
      status: 404,
      code: "not_found",
      message: "gone",
    }));
    await expect(fake("/api/v1/x", {}, ({ body }) => body)).rejects.toMatchObject({
      kind: "http", status: 404, code: "not_found",
    });
    expect(fake.calls).toHaveLength(1);
    expect(fake.calls[0]!.method).toBe("GET");
  });

  it("requestJson maps transport HTTP errors onto APIError with status/code", async () => {
    const previous = process.env.NEXT_PUBLIC_API_URL;
    delete process.env.NEXT_PUBLIC_API_URL;
    const impl = fetchMock(async () => jsonResponse({ error: { code: "invalid_credentials", message: "nope" } }, { status: 401 }));
    impl.mockResolvedValueOnce(jsonResponse({ error: { code: "invalid_credentials", message: "nope" } }, { status: 401 }));
    impl.mockResolvedValueOnce(jsonResponse({ user: { id: "u1" } }));
    const spy = vi.spyOn(globalThis, "fetch").mockImplementation(impl);
    try {
      const failure = await requestJson("/api/v1/auth/login", { method: "POST", body: {} }, value => value).then(
        () => null,
        (error: unknown) => error,
      );
      expect(failure).toBeInstanceOf(APIError);
      expect(failure).toMatchObject({ status: 401, code: "invalid_credentials" });
      expect(await requestJson("/api/v1/auth/me", {}, value => value)).toEqual({ user: { id: "u1" } });
      expect(initOf(impl, 0)).toMatchObject({ credentials: "same-origin" });
      void spy;
    } finally {
      vi.restoreAllMocks();
      if (previous !== undefined) process.env.NEXT_PUBLIC_API_URL = previous;
    }
  });
});
